package database

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrInterviewNotFound = errors.New("interview not found")
var ErrInterviewConflict = errors.New("interview state changed")
var ErrInterviewAvailabilityInvalid = errors.New("interview availability is invalid")
var ErrInterviewCalendarNotConnected = errors.New("no Google Calendar is connected for this interview")
var ErrInterviewAlternateSlot = errors.New("another interview slot must be selected")
var ErrInterviewBookingPending = errors.New("another interview time is already being booked")

type InterviewRepository struct{ pool *pgxpool.Pool }

func NewInterviewRepository(pool *pgxpool.Pool) *InterviewRepository {
	return &InterviewRepository{pool: pool}
}

type GoogleConnection struct{ AccountID, AccountType, Email, EncryptedRefreshToken string }

func (r *InterviewRepository) PutOAuthState(ctx context.Context, hash []byte, id, kind string) error {
	_, err := r.pool.Exec(ctx, `WITH expired AS (
		DELETE FROM interview_google_oauth_states WHERE expires_at <= statement_timestamp() RETURNING state_hash
	)
	INSERT INTO interview_google_oauth_states(state_hash,account_id,account_type,expires_at)
	VALUES($1,$2::uuid,$3,statement_timestamp()+interval '10 minutes')`, hash, id, kind)
	return err
}
func (r *InterviewRepository) ConsumeOAuthState(ctx context.Context, hash []byte) (GoogleConnection, error) {
	var c GoogleConnection
	err := r.pool.QueryRow(ctx, `DELETE FROM interview_google_oauth_states WHERE state_hash=$1 AND expires_at>now() RETURNING account_id::text,account_type`, hash).Scan(&c.AccountID, &c.AccountType)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrInterviewNotFound
	}
	return c, err
}
func (r *InterviewRepository) SaveGoogleConnection(ctx context.Context, c GoogleConnection) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO interview_google_connections(account_id,account_type,google_email,encrypted_refresh_token) VALUES($1::uuid,$2,$3,$4) ON CONFLICT(account_type,account_id) DO UPDATE SET google_email=excluded.google_email,encrypted_refresh_token=excluded.encrypted_refresh_token,updated_at=now()`, c.AccountID, c.AccountType, c.Email, c.EncryptedRefreshToken)
	return err
}
func (r *InterviewRepository) GetGoogleConnection(ctx context.Context, id, kind string) (GoogleConnection, error) {
	var c GoogleConnection
	err := r.pool.QueryRow(ctx, `SELECT account_id::text,account_type,google_email,encrypted_refresh_token FROM interview_google_connections WHERE account_id=$1::uuid AND account_type=$2`, id, kind).Scan(&c.AccountID, &c.AccountType, &c.Email, &c.EncryptedRefreshToken)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrInterviewNotFound
	}
	return c, err
}

type createInterviewMeeting func(GoogleConnection, []string, string, time.Time, time.Time) (string, string, error)

func (r *InterviewRepository) ConfirmWithGoogle(ctx context.Context, id, candidate string, slot InterviewSlot, create createInterviewMeeting) (json.RawMessage, error) {
	return r.confirmInterview(ctx, id, candidate, slot, "", create)
}

func (r *InterviewRepository) QueueConfirmation(ctx context.Context, id, candidate string, slot InterviewSlot) (json.RawMessage, error) {
	return r.confirmInterview(ctx, id, candidate, slot, "", nil)
}

func (r *InterviewRepository) confirmInterview(ctx context.Context, id, candidate string, slot InterviewSlot, requestID string, create createInterviewMeeting) (json.RawMessage, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var current InterviewSlot
	var status, pipelineStatus, stageStatus, candidateID, candidateEmail, title, companyID string
	var stageStart, stageEnd time.Time
	var duration int
	err = tx.QueryRow(ctx, `SELECT i.status,pe.status,se.status,i.scheduled_start_at,i.scheduled_end_at,a.cand_id::text,c.email,coalesce(s.name,'Interview'),coalesce((s.interview_configuration->>'durationMinutes')::int,0),s.scheduled_start_at,s.scheduled_end_at,j.company_id::text
	FROM interviews i JOIN stage_executions se ON se.id=i.stage_execution_id JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id JOIN applications a ON a.id=pe.application_id JOIN candidates c ON c.id=a.cand_id JOIN pipeline_stages s ON s.id=se.stage_id JOIN job_postings j ON j.id=a.posting_id
	WHERE i.id=$1::uuid FOR UPDATE OF i,pe,se`, id).Scan(&status, &pipelineStatus, &stageStatus, &current.StartAt, &current.EndAt, &candidateID, &candidateEmail, &title, &duration, &stageStart, &stageEnd, &companyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrInterviewNotFound
	}
	if err != nil {
		return nil, err
	}
	if candidateID != candidate {
		return nil, ErrInterviewNotFound
	}
	var request interviewBookingRequest
	if requestID != "" {
		request, err = getDueInterviewBooking(ctx, tx, requestID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if status != "pending_confirmation" || !activeInterviewExecution(pipelineStatus, stageStatus) {
			return nil, finishInterviewBooking(ctx, tx, requestID, "cancelled")
		}
		if !slot.StartAt.After(time.Now()) || time.Since(request.createdAt) >= 15*time.Minute {
			return nil, failInterviewBooking(ctx, tx, id, request, false)
		}
	}
	if !activeInterviewExecution(pipelineStatus, stageStatus) {
		return nil, ErrInterviewConflict
	}
	if status == "confirmed" && slot.StartAt.Equal(current.StartAt) && slot.EndAt.Equal(current.EndAt) {
		var existing json.RawMessage
		err = tx.QueryRow(ctx, `SELECT jsonb_build_object('id',id,'stageExecutionId',stage_execution_id,'scheduledStartAt',scheduled_start_at,'scheduledEndAt',scheduled_end_at,'status',status,'provider',provider,'joinUrl',join_url,'rescheduleCount',reschedule_count,'createdAt',created_at,'updatedAt',updated_at) FROM interviews WHERE id=$1::uuid`, id).Scan(&existing)
		return existing, err
	}
	if status != "pending_confirmation" || duration < 1 || !slot.StartAt.After(time.Now()) || slot.EndAt.Sub(slot.StartAt) != time.Duration(duration)*time.Minute || slot.StartAt.Before(stageStart) || slot.EndAt.After(stageEnd) {
		if requestID != "" {
			return nil, failInterviewBooking(ctx, tx, id, request, false)
		}
		return nil, ErrInterviewConflict
	}
	if create == nil {
		if pending, err := existingInterviewBooking(ctx, tx, id, slot); pending || err != nil {
			if err != nil {
				return nil, err
			}
			return json.RawMessage(`{"bookingStatus":"pending"}`), nil
		}
	}
	rows, err := tx.Query(ctx, `SELECT coalesce(ia.staff_interviewer_id::text,''),coalesce(ia.interviewer_email,''),ia.available_slots FROM interviewer_assignments ia WHERE ia.interview_id=$1::uuid ORDER BY ia.assigned_at,ia.interviewer_id`, id)
	if err != nil {
		return nil, err
	}
	var organizer GoogleConnection
	var emails []string
	interviewerIDs := make([]string, 0)
	common := true
	count := 0
	for rows.Next() {
		var interviewer, email string
		var raw []byte
		if err = rows.Scan(&interviewer, &email, &raw); err != nil {
			rows.Close()
			return nil, err
		}
		count++
		if interviewer != "" {
			interviewerIDs = append(interviewerIDs, interviewer)
		}
		emails = append(emails, email)
		var slots []InterviewSlot
		if err = json.Unmarshal(raw, &slots); err != nil {
			rows.Close()
			return nil, err
		}
		found := false
		for _, available := range slots {
			if !slot.StartAt.Before(available.StartAt) && !slot.EndAt.After(available.EndAt) {
				found = true
				break
			}
		}
		common = common && found
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if count == 0 || !common {
		if requestID != "" {
			return nil, failInterviewBooking(ctx, tx, id, request, false)
		}
		return nil, ErrInterviewConflict
	}
	if requestID != "" {
		err = tx.QueryRow(ctx, `SELECT account_id::text,account_type,google_email,encrypted_refresh_token FROM interview_google_connections WHERE account_id=$1::uuid AND account_type=$2`, request.organizerID, request.organizerType).Scan(&organizer.AccountID, &organizer.AccountType, &organizer.Email, &organizer.EncryptedRefreshToken)
	} else {
		err = tx.QueryRow(ctx, `SELECT account_id::text,account_type,google_email,encrypted_refresh_token
			FROM interview_google_connections
			WHERE (account_type='company' AND account_id=$1::uuid)
			   OR (account_type='interviewer' AND account_id::text=ANY($2::text[]))
			ORDER BY account_type,array_position($2::text[],account_id::text) LIMIT 1`, companyID, interviewerIDs).
			Scan(&organizer.AccountID, &organizer.AccountType, &organizer.Email, &organizer.EncryptedRefreshToken)
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if organizer.AccountID == "" {
		if requestID != "" {
			return nil, failInterviewBooking(ctx, tx, id, request, true)
		}
		return nil, ErrInterviewCalendarNotConnected
	}
	for _, email := range emails {
		if strings.TrimSpace(email) == "" {
			if requestID != "" {
				return nil, failInterviewBooking(ctx, tx, id, request, false)
			}
			return nil, ErrInterviewConflict
		}
	}
	if create == nil {
		if _, err := tx.Exec(ctx, `INSERT INTO interview_booking_requests
			(interview_id,candidate_id,start_at,end_at,organizer_account_id,organizer_account_type)
			VALUES ($1::uuid,$2::uuid,$3,$4,$5::uuid,$6)`, id, candidate, slot.StartAt, slot.EndAt, organizer.AccountID, organizer.AccountType); err != nil {
			return nil, err
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
		return json.RawMessage(`{"bookingStatus":"pending"}`), nil
	}
	if err := lockGoogleCalendar(ctx, tx, organizer.AccountType, organizer.AccountID); err != nil {
		return nil, err
	}
	emails = append(emails, candidateEmail)
	eventID, joinURL, err := create(organizer, emails, title, slot.StartAt, slot.EndAt)
	if err == nil && (eventID == "" || joinURL == "") {
		err = errors.New("google did not return a meeting link")
	}
	if err != nil {
		if requestID != "" {
			return nil, failInterviewBooking(ctx, tx, id, request, !errors.Is(err, ErrInterviewAlternateSlot))
		}
		return nil, err
	}
	var result json.RawMessage
	err = tx.QueryRow(ctx, `UPDATE interviews SET scheduled_start_at=$2,scheduled_end_at=$3,status='confirmed',provider='google_calendar',google_event_id=$4,provider_meeting_id=$4,join_url=$5,candidate_email=$6,organizer_account_id=$7::uuid,organizer_account_type=$8,confirmed_at=statement_timestamp(),updated_at=statement_timestamp() WHERE id=$1::uuid RETURNING jsonb_build_object('id',id,'stageExecutionId',stage_execution_id,'scheduledStartAt',scheduled_start_at,'scheduledEndAt',scheduled_end_at,'status',status,'provider',provider,'joinUrl',join_url,'rescheduleCount',reschedule_count,'createdAt',created_at,'updatedAt',updated_at)`, id, slot.StartAt, slot.EndAt, eventID, joinURL, candidateEmail, organizer.AccountID, organizer.AccountType).Scan(&result)
	if err != nil {
		return nil, err
	}
	if err = enqueueInterviewParticipantNotice(ctx, tx, id, "interview.confirmed", "Interview confirmed", "Your interview is confirmed. Open the interview details for the schedule and Google Meet link."); err != nil {
		return nil, err
	}
	if requestID != "" {
		return result, finishInterviewBooking(ctx, tx, requestID, "confirmed")
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *InterviewRepository) RescheduleWithGoogle(ctx context.Context, id, candidate string, slot InterviewSlot, update func(GoogleConnection, string, time.Time, time.Time) error) (json.RawMessage, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var currentStart, currentEnd, stageStart, stageEnd time.Time
	var status, pipelineStatus, stageStatus, candidateID, eventID, organizerID, kind string
	var duration, count int
	err = tx.QueryRow(ctx, `SELECT i.status,pe.status,se.status,i.scheduled_start_at,i.scheduled_end_at,i.reschedule_count,coalesce(i.google_event_id,''),coalesce(i.organizer_account_id::text,''),coalesce(i.organizer_account_type,''),a.cand_id::text,coalesce((s.interview_configuration->>'durationMinutes')::int,0),s.scheduled_start_at,s.scheduled_end_at
	FROM interviews i JOIN stage_executions se ON se.id=i.stage_execution_id JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id JOIN applications a ON a.id=pe.application_id JOIN pipeline_stages s ON s.id=se.stage_id WHERE i.id=$1::uuid FOR UPDATE OF i,pe,se`, id).Scan(&status, &pipelineStatus, &stageStatus, &currentStart, &currentEnd, &count, &eventID, &organizerID, &kind, &candidateID, &duration, &stageStart, &stageEnd)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrInterviewNotFound
	}
	if err != nil {
		return nil, err
	}
	if candidateID != candidate {
		return nil, ErrInterviewNotFound
	}
	if !activeInterviewExecution(pipelineStatus, stageStatus) {
		return nil, ErrInterviewConflict
	}
	if status == "confirmed" && slot.StartAt.Equal(currentStart) && slot.EndAt.Equal(currentEnd) {
		var existing json.RawMessage
		err = tx.QueryRow(ctx, `SELECT jsonb_build_object('id',id,'stageExecutionId',stage_execution_id,'scheduledStartAt',scheduled_start_at,'scheduledEndAt',scheduled_end_at,'status',status,'provider',provider,'joinUrl',join_url,'rescheduleCount',reschedule_count,'createdAt',created_at,'updatedAt',updated_at) FROM interviews WHERE id=$1::uuid`, id).Scan(&existing)
		return existing, err
	}
	if status != "confirmed" || count >= 2 || time.Until(currentStart) < 24*time.Hour || duration < 1 || !slot.StartAt.After(time.Now()) || slot.EndAt.Sub(slot.StartAt) != time.Duration(duration)*time.Minute || slot.StartAt.Before(stageStart) || slot.EndAt.After(stageEnd) {
		return nil, ErrInterviewConflict
	}
	rows, err := tx.Query(ctx, `SELECT ia.interviewer_id::text,coalesce(ia.interviewer_email,''),ia.available_slots FROM interviewer_assignments ia WHERE ia.interview_id=$1::uuid ORDER BY ia.assigned_at,ia.interviewer_id`, id)
	if err != nil {
		return nil, err
	}
	var emails []string
	common := true
	assignmentCount := 0
	var connection GoogleConnection
	for rows.Next() {
		var interviewer, email string
		var raw []byte
		if err = rows.Scan(&interviewer, &email, &raw); err != nil {
			rows.Close()
			return nil, err
		}
		assignmentCount++
		emails = append(emails, email)
		var slots []InterviewSlot
		if err = json.Unmarshal(raw, &slots); err != nil {
			rows.Close()
			return nil, err
		}
		found := false
		for _, candidateSlot := range slots {
			if !slot.StartAt.Before(candidateSlot.StartAt) && !slot.EndAt.After(candidateSlot.EndAt) {
				found = true
				break
			}
		}
		common = common && found
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if assignmentCount == 0 || !common || (slot.StartAt.Before(currentEnd) && slot.EndAt.After(currentStart)) {
		return nil, ErrInterviewConflict
	}
	err = tx.QueryRow(ctx, `SELECT account_id::text,account_type,google_email,encrypted_refresh_token FROM interview_google_connections WHERE account_id=$1::uuid AND account_type=$2`, organizerID, kind).Scan(&connection.AccountID, &connection.AccountType, &connection.Email, &connection.EncryptedRefreshToken)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrInterviewCalendarNotConnected
	}
	if err != nil {
		return nil, err
	}
	if err := lockGoogleCalendar(ctx, tx, kind, organizerID); err != nil {
		return nil, err
	}
	for _, email := range emails {
		if strings.TrimSpace(email) == "" {
			return nil, ErrInterviewConflict
		}
	}
	if err = update(connection, eventID, slot.StartAt, slot.EndAt); err != nil {
		return nil, err
	}
	var result json.RawMessage
	err = tx.QueryRow(ctx, `UPDATE interviews SET scheduled_start_at=$2,scheduled_end_at=$3,reschedule_count=reschedule_count+1,reschedule_history=reschedule_history||jsonb_build_array(jsonb_build_object('previousStartAt',scheduled_start_at,'previousEndAt',scheduled_end_at,'newStartAt',$2::timestamptz,'newEndAt',$3::timestamptz,'rescheduledAt',statement_timestamp())),updated_at=statement_timestamp() WHERE id=$1::uuid RETURNING jsonb_build_object('id',id,'stageExecutionId',stage_execution_id,'scheduledStartAt',scheduled_start_at,'scheduledEndAt',scheduled_end_at,'status',status,'provider',provider,'joinUrl',join_url,'rescheduleCount',reschedule_count,'createdAt',created_at,'updatedAt',updated_at)`, id, slot.StartAt, slot.EndAt).Scan(&result)
	if err != nil {
		return nil, err
	}
	if err = enqueueInterviewParticipantNotice(ctx, tx, id, "interview.rescheduled", "Interview rescheduled", "The interview time has changed. Open the interview details for the updated schedule and Google Meet link."); err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return result, nil
}

func activeInterviewExecution(pipelineStatus, stageStatus string) bool {
	return pipelineStatus == "active" && (stageStatus == "available" || stageStatus == "in_progress")
}

// Serialize AMARA bookings that use the same Google calendar. Without this
// lock, two interview transactions could both observe a free slot before
// either event appears in Google Calendar's FreeBusy response.
func lockGoogleCalendar(ctx context.Context, tx pgx.Tx, accountType, accountID string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, accountType+":"+accountID)
	return err
}

func enqueueInterviewParticipantNotice(ctx context.Context, tx pgx.Tx, interviewID, eventType, title, body string) error {
	return enqueueInterviewParticipantNoticeWithRevision(ctx, tx, interviewID, "", eventType, title, body)
}

func enqueueInterviewParticipantNoticeWithRevision(ctx context.Context, tx pgx.Tx, interviewID, revision, eventType, title, body string) error {
	_, err := tx.Exec(ctx, `WITH event AS (
		SELECT i.id,i.scheduled_start_at,i.join_url,pe.application_id,a.cand_id,coalesce(i.candidate_email,c.email) candidate_email,
			j.title job_title
		FROM interviews i JOIN stage_executions se ON se.id=i.stage_execution_id
		JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id JOIN applications a ON a.id=pe.application_id
		JOIN candidates c ON c.id=a.cand_id JOIN job_postings j ON j.id=a.posting_id WHERE i.id=$1::uuid
	), recipients AS (
		SELECT 'candidate'::text account_type,e.cand_id account_id,e.candidate_email email,e.id,e.scheduled_start_at,
			e.application_id,e.job_title,e.join_url,'/candidate/interviews/'||e.id::text action_url
		FROM event e
		UNION ALL
		SELECT CASE WHEN ia.company_id IS NOT NULL THEN 'company' ELSE 'interviewer' END,
			ia.interviewer_id,ia.interviewer_email,e.id,e.scheduled_start_at,e.application_id,e.job_title,e.join_url,
			CASE WHEN ia.company_id IS NOT NULL THEN '/employer/interviews' ELSE '/interviewer/interviews' END
		FROM event e JOIN interviewer_assignments ia ON ia.interview_id=e.id
	)
	INSERT INTO notifications(account_type,account_id,event_key,event_type,title,body,action_url,metadata,resource_id,source_revision,email_to,email_subject,email_status,email_next_attempt_at)
	SELECT account_type,account_id,$2||':'||id::text||':'||coalesce(nullif($5,''),scheduled_start_at::text)||':'||account_type||':'||account_id::text,
		$2,$3,$4,action_url,
		jsonb_build_object('factLabel','Interview','factValue',job_title,'detail',
			CASE WHEN join_url IS NOT NULL THEN 'Starts '||to_char(scheduled_start_at AT TIME ZONE 'UTC','Dy, Mon DD, YYYY HH12:MI AM')||' UTC. Join via Google Meet: '||join_url END),
		id,coalesce(nullif($5,''),scheduled_start_at::text),NULLIF(btrim(email),''),$3,CASE WHEN email IS NULL OR btrim(email)='' THEN 'skipped' ELSE 'pending' END,
		CASE WHEN email IS NULL OR btrim(email)='' THEN NULL ELSE statement_timestamp() END
	FROM recipients ON CONFLICT(event_key) DO NOTHING`, interviewID, eventType, title, body, revision)
	return err
}
func (r *InterviewRepository) DeleteGoogleConnection(ctx context.Context, id, kind string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM interview_google_connections WHERE account_id=$1::uuid AND account_type=$2`, id, kind)
	return err
}

func (r *InterviewRepository) NotificationRecipients(ctx context.Context, id string) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT recipient FROM (
		SELECT c.email AS recipient FROM interviews i
		JOIN stage_executions se ON se.id=i.stage_execution_id
		JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
		JOIN applications a ON a.id=pe.application_id
		JOIN candidates c ON c.id=a.cand_id WHERE i.id=$1::uuid
		UNION
		SELECT ia.interviewer_email AS recipient FROM interviewer_assignments ia WHERE ia.interview_id=$1::uuid
	) recipients WHERE nullif(btrim(recipient),'') IS NOT NULL ORDER BY recipient`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var recipients []string
	for rows.Next() {
		var recipient string
		if err := rows.Scan(&recipient); err != nil {
			return nil, err
		}
		recipients = append(recipients, recipient)
	}
	return recipients, rows.Err()
}

type InterviewSlot struct {
	StartAt time.Time `json:"startAt"`
	EndAt   time.Time `json:"endAt"`
}

func (r *InterviewRepository) List(ctx context.Context, company, interviewer, candidate string, limit, offset int) (json.RawMessage, error) {
	var result json.RawMessage
	err := r.pool.QueryRow(ctx, `WITH accessible AS (
		SELECT i.id,i.stage_execution_id,a.id AS application_id,pe.anonymous_identifier::text AS anonymous_identifier,j.title AS job_title,s.name AS stage_name,
			(EXISTS (SELECT 1 FROM interview_google_connections gc WHERE gc.account_type='company' AND gc.account_id=j.company_id)
			 OR EXISTS (SELECT 1 FROM interviewer_assignments ia JOIN interview_google_connections gc ON gc.account_type='interviewer' AND gc.account_id=ia.staff_interviewer_id WHERE ia.interview_id=i.id)) AS calendar_ready,
			i.scheduled_start_at,i.scheduled_end_at,i.status,i.outcome,i.provider,i.join_url,i.reschedule_count,i.created_at,i.updated_at,
			EXISTS(SELECT 1 FROM interviewer_assignments ia WHERE ia.interview_id=i.id AND ia.company_id::text=$1) AS manager_assigned
		FROM interviews i JOIN stage_executions se ON se.id=i.stage_execution_id
		JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id JOIN applications a ON a.id=pe.application_id
		JOIN job_postings j ON j.id=a.posting_id JOIN pipeline_stages s ON s.id=se.stage_id
		WHERE ($1<>'' AND j.company_id::text=$1) OR ($2<>'' AND EXISTS(SELECT 1 FROM interviewer_assignments ia WHERE ia.interview_id=i.id AND ia.staff_interviewer_id::text=$2)) OR ($5<>'' AND a.cand_id::text=$5)
	), page AS (SELECT * FROM accessible ORDER BY scheduled_start_at,id LIMIT $3 OFFSET $4)
	SELECT jsonb_build_object('data',coalesce((SELECT jsonb_agg(jsonb_build_object('id',id,'stageExecutionId',stage_execution_id,
		'applicationId',application_id,'anonymousIdentifier',anonymous_identifier,'jobTitle',job_title,'stageName',stage_name,'calendarReady',calendar_ready,'hiringManagerAssigned',manager_assigned,
		'scheduledStartAt',scheduled_start_at,'scheduledEndAt',scheduled_end_at,'status',status,'outcome',outcome,
		'provider',provider,'joinUrl',join_url,'rescheduleCount',reschedule_count,'createdAt',created_at,'updatedAt',updated_at)
		ORDER BY scheduled_start_at,id) FROM page),'[]'::jsonb),
		'pagination',jsonb_build_object('limit',$3,'offset',$4,'total',(SELECT count(*) FROM accessible)))`, company, interviewer, limit, offset, candidate).Scan(&result)
	return result, err
}

func (r *InterviewRepository) Get(ctx context.Context, id, company, interviewer, candidate string) (json.RawMessage, error) {
	var result json.RawMessage
	err := r.pool.QueryRow(ctx, `SELECT jsonb_build_object('id',i.id,'stageExecutionId',i.stage_execution_id,'applicationId',a.id,
		'anonymousIdentifier',pe.anonymous_identifier,'jobTitle',j.title,'stageName',s.name,
		'hiringManagerAssigned',EXISTS(SELECT 1 FROM interviewer_assignments ia WHERE ia.interview_id=i.id AND ia.company_id::text=$2),
		'bookingStatus',CASE WHEN i.status='pending_confirmation' THEN (
			SELECT coalesce(br.outcome,'pending') FROM interview_booking_requests br WHERE br.interview_id=i.id
			ORDER BY br.created_at DESC,br.id DESC LIMIT 1) END,
		'calendarReady',(EXISTS (SELECT 1 FROM interview_google_connections gc WHERE gc.account_type='company' AND gc.account_id=j.company_id)
		 OR EXISTS (SELECT 1 FROM interviewer_assignments ia JOIN interview_google_connections gc ON gc.account_type='interviewer' AND gc.account_id=ia.staff_interviewer_id WHERE ia.interview_id=i.id)),
		'scheduledStartAt',i.scheduled_start_at,'scheduledEndAt',i.scheduled_end_at,'status',i.status,'outcome',i.outcome,
		'provider',i.provider,'joinUrl',i.join_url,'rescheduleCount',i.reschedule_count,'createdAt',i.created_at,'updatedAt',i.updated_at)
	FROM interviews i JOIN stage_executions se ON se.id=i.stage_execution_id
	JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id JOIN applications a ON a.id=pe.application_id
	JOIN job_postings j ON j.id=a.posting_id JOIN pipeline_stages s ON s.id=se.stage_id WHERE i.id=$1::uuid AND
	(($2<>'' AND j.company_id::text=$2) OR ($3<>'' AND EXISTS(SELECT 1 FROM interviewer_assignments ia WHERE ia.interview_id=i.id AND ia.staff_interviewer_id::text=$3)) OR ($4<>'' AND a.cand_id::text=$4))`, id, company, interviewer, candidate).Scan(&result)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrInterviewNotFound
	}
	return result, err
}

func (r *InterviewRepository) ForApplication(ctx context.Context, application, candidate string) (json.RawMessage, error) {
	var result json.RawMessage
	err := r.pool.QueryRow(ctx, `SELECT coalesce(jsonb_agg(jsonb_build_object('id',i.id,'stageExecutionId',i.stage_execution_id,'calendarReady',(EXISTS (SELECT 1 FROM interview_google_connections gc WHERE gc.account_type='company' AND gc.account_id=j.company_id) OR EXISTS (SELECT 1 FROM interviewer_assignments ia JOIN interview_google_connections gc ON gc.account_type='interviewer' AND gc.account_id=ia.staff_interviewer_id WHERE ia.interview_id=i.id)),'scheduledStartAt',i.scheduled_start_at,'scheduledEndAt',i.scheduled_end_at,'status',i.status,'outcome',i.outcome,'provider',i.provider,'joinUrl',i.join_url,'rescheduleCount',i.reschedule_count,'createdAt',i.created_at,'updatedAt',i.updated_at) ORDER BY i.scheduled_start_at),'[]'::jsonb)
	FROM interviews i JOIN stage_executions se ON se.id=i.stage_execution_id JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id JOIN applications a ON a.id=pe.application_id JOIN job_postings j ON j.id=a.posting_id
	WHERE a.id=$1::uuid AND a.cand_id=$2::uuid AND pe.status='active' AND se.status IN ('available','in_progress','held')`, application, candidate).Scan(&result)
	return result, err
}

func (r *InterviewRepository) SaveAvailability(ctx context.Context, id, interviewer, kind string, slots []InterviewSlot) ([]InterviewSlot, error) {
	if len(slots) > 100 {
		return nil, ErrInterviewAvailabilityInvalid
	}
	slots = append(make([]InterviewSlot, 0, len(slots)), slots...)
	sort.Slice(slots, func(i, j int) bool { return slots[i].StartAt.Before(slots[j].StartAt) })
	for i, slot := range slots {
		if slot.StartAt.IsZero() || !slot.EndAt.After(slot.StartAt) || slot.EndAt.Sub(slot.StartAt) > 12*time.Hour {
			return nil, ErrInterviewAvailabilityInvalid
		}
		if i > 0 && slots[i-1].EndAt.After(slot.StartAt) {
			return nil, ErrInterviewAvailabilityInvalid
		}
	}
	var stageStart, stageEnd time.Time
	var status string
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	err = tx.QueryRow(ctx, `SELECT i.status,s.scheduled_start_at,s.scheduled_end_at
		FROM interviews i JOIN stage_executions se ON se.id=i.stage_execution_id JOIN pipeline_stages s ON s.id=se.stage_id
		WHERE i.id=$1::uuid AND EXISTS (SELECT 1 FROM interviewer_assignments ia WHERE ia.interview_id=i.id AND ia.interviewer_id=$2::uuid AND (ia.company_id IS NOT NULL)=($3='company'))
		FOR UPDATE OF i`, id, interviewer, kind).Scan(&status, &stageStart, &stageEnd)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrInterviewNotFound
	}
	if err != nil {
		return nil, err
	}
	if status != "pending_confirmation" {
		return nil, ErrInterviewConflict
	}
	for _, slot := range slots {
		if slot.StartAt.Before(stageStart) || slot.EndAt.After(stageEnd) {
			return nil, ErrInterviewAvailabilityInvalid
		}
	}
	body, err := json.Marshal(slots)
	if err != nil {
		return nil, err
	}
	tag, err := tx.Exec(ctx, `UPDATE interviewer_assignments ia SET available_slots=$3::jsonb
	FROM interviews i
	WHERE ia.interview_id=i.id AND i.id=$1::uuid AND ia.interviewer_id=$2::uuid
	AND i.status='pending_confirmation' AND (ia.company_id IS NOT NULL)=($4='company')`, id, interviewer, body, kind)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrInterviewConflict
	}
	return slots, tx.Commit(ctx)
}

func (r *InterviewRepository) Availability(ctx context.Context, id, company, interviewer, candidate string, ownCompany bool) (json.RawMessage, error) {
	var duration int
	var status string
	var current InterviewSlot
	err := r.pool.QueryRow(ctx, `SELECT i.status,i.scheduled_start_at,i.scheduled_end_at,coalesce((s.interview_configuration->>'durationMinutes')::int,0)
	FROM interviews i JOIN stage_executions se ON se.id=i.stage_execution_id JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
	JOIN applications a ON a.id=pe.application_id JOIN job_postings j ON j.id=a.posting_id
	JOIN pipeline_stages s ON s.id=se.stage_id
	WHERE i.id=$1::uuid AND (($2<>'' AND j.company_id::text=$2) OR ($3<>'' AND EXISTS(SELECT 1 FROM interviewer_assignments x WHERE x.interview_id=i.id AND x.staff_interviewer_id::text=$3)) OR ($4<>'' AND a.cand_id::text=$4))`, id, company, interviewer, candidate).Scan(&status, &current.StartAt, &current.EndAt, &duration)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrInterviewNotFound
	}
	if err != nil {
		return nil, err
	}
	if interviewer != "" || ownCompany {
		if ownCompany {
			interviewer = company
		}
		var own json.RawMessage
		err = r.pool.QueryRow(ctx, `SELECT available_slots FROM interviewer_assignments
			WHERE interview_id=$1::uuid AND interviewer_id=$2::uuid AND (company_id IS NOT NULL)=$3`,
			id, interviewer, ownCompany).Scan(&own)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrInterviewNotFound
		}
		return own, err
	}
	rows, err := r.pool.Query(ctx, `SELECT available_slots FROM interviewer_assignments WHERE interview_id=$1::uuid ORDER BY interviewer_id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var common []InterviewSlot
	first := true
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		var slots []InterviewSlot
		if err = json.Unmarshal(raw, &slots); err != nil {
			return nil, err
		}
		if first {
			common = slots
			first = false
			continue
		}
		common = intersectAvailability(common, slots)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	choices := make([]InterviewSlot, 0)
	var failedSlot InterviewSlot
	if status == "pending_confirmation" && candidate != "" {
		err = r.pool.QueryRow(ctx, `SELECT start_at,end_at FROM (
			SELECT start_at,end_at,outcome FROM interview_booking_requests WHERE interview_id=$1::uuid
			ORDER BY created_at DESC,id DESC LIMIT 1
		) last_request WHERE outcome='choose_another_slot'`, id).Scan(&failedSlot.StartAt, &failedSlot.EndAt)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	if duration > 0 {
		length := time.Duration(duration) * time.Minute
		const step = 30 * time.Minute
		for _, window := range common {
			now := time.Now()
			start := window.StartAt
			if !start.After(now) {
				start = start.Add((now.Sub(start)/step + 1) * step)
			}
			for ; !start.Add(length).After(window.EndAt); start = start.Add(step) {
				end := start.Add(length)
				if start.Equal(failedSlot.StartAt) && end.Equal(failedSlot.EndAt) {
					continue
				}
				if status == "confirmed" && start.Before(current.EndAt) && end.After(current.StartAt) {
					continue
				}
				choices = append(choices, InterviewSlot{StartAt: start, EndAt: end})
			}
		}
	}
	result, err := json.Marshal(choices)
	return result, err
}

func intersectAvailability(left, right []InterviewSlot) []InterviewSlot {
	var intersections []InterviewSlot
	for _, a := range left {
		for _, b := range right {
			start := a.StartAt
			if b.StartAt.After(start) {
				start = b.StartAt
			}
			end := a.EndAt
			if b.EndAt.Before(end) {
				end = b.EndAt
			}
			if end.After(start) {
				intersections = append(intersections, InterviewSlot{StartAt: start, EndAt: end})
			}
		}
	}
	sort.Slice(intersections, func(i, j int) bool { return intersections[i].StartAt.Before(intersections[j].StartAt) })
	return intersections
}

func (r *InterviewRepository) SaveFeedback(ctx context.Context, id, interviewer, kind, notes, recommendation string, ratings map[string]int, submit bool) (json.RawMessage, error) {
	encoded, err := json.Marshal(ratings)
	if err != nil {
		return nil, err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var status, outcome string
	var alreadySubmitted bool
	err = tx.QueryRow(ctx, `SELECT i.status,coalesce(i.outcome,''),f.submitted_at IS NOT NULL
		FROM interviews i JOIN interviewer_assignments ia ON ia.interview_id=i.id AND ia.interviewer_id=$2::uuid
		LEFT JOIN interview_feedback f ON f.interview_id=i.id AND f.interviewer_id=ia.interviewer_id
		WHERE i.id=$1::uuid AND (ia.company_id IS NOT NULL)=($3='company') FOR UPDATE OF i`, id, interviewer, kind).Scan(&status, &outcome, &alreadySubmitted)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrInterviewNotFound
	}
	if err != nil {
		return nil, err
	}
	if alreadySubmitted || (submit && (status != "completed" || outcome != "held")) ||
		(!submit && status != "confirmed" && (status != "completed" || outcome != "held")) {
		return nil, ErrInterviewConflict
	}
	var result json.RawMessage
	err = tx.QueryRow(ctx, `INSERT INTO interview_feedback(id,interview_id,interviewer_id,notes,notes_updated_at,ratings,recommendation,submitted_at,updated_at)
	SELECT gen_random_uuid(),i.id,ia.interviewer_id,nullif($3,''),CASE WHEN $3<>'' THEN statement_timestamp() END,$4::jsonb,nullif(btrim($5),''),CASE WHEN $6 THEN statement_timestamp() END,statement_timestamp()
	FROM interviews i JOIN interviewer_assignments ia ON ia.interview_id=i.id AND ia.interviewer_id=$2::uuid
	WHERE i.id=$1::uuid AND (i.status='confirmed' OR (i.status='completed' AND i.outcome='held'))
	ON CONFLICT(interview_id,interviewer_id) DO UPDATE SET
		notes=CASE WHEN interview_feedback.submitted_at IS NULL THEN nullif($3,'') ELSE interview_feedback.notes END,
		notes_updated_at=CASE WHEN interview_feedback.submitted_at IS NULL AND $3<>'' THEN statement_timestamp() ELSE interview_feedback.notes_updated_at END,
		ratings=CASE WHEN interview_feedback.submitted_at IS NULL THEN $4::jsonb ELSE interview_feedback.ratings END,
		recommendation=CASE WHEN interview_feedback.submitted_at IS NULL THEN nullif(btrim($5),'') ELSE interview_feedback.recommendation END,
		submitted_at=CASE WHEN interview_feedback.submitted_at IS NULL AND $6 THEN statement_timestamp() ELSE interview_feedback.submitted_at END,
		updated_at=statement_timestamp()
	RETURNING jsonb_build_object('id',id,'interviewId',interview_id,'interviewerId',interviewer_id,'notes',notes,'notesUpdatedAt',notes_updated_at,'ratings',ratings,'recommendation',recommendation,'submittedAt',submitted_at,'createdAt',created_at,'updatedAt',updated_at)`, id, interviewer, notes, encoded, recommendation, submit).Scan(&result)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrInterviewNotFound
	}
	if err != nil {
		return nil, err
	}
	if submit {
		tag, e := tx.Exec(ctx, `UPDATE interviewer_assignments SET scorecard_status='submitted' WHERE interview_id=$1::uuid AND interviewer_id=$2::uuid`, id, interviewer)
		if e != nil {
			return nil, e
		}
		if tag.RowsAffected() == 0 {
			return nil, ErrInterviewNotFound
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return result, nil
}

func (r *InterviewRepository) MyFeedback(ctx context.Context, id, interviewer, kind string) (json.RawMessage, error) {
	var result json.RawMessage
	err := r.pool.QueryRow(ctx, `SELECT CASE WHEN f.id IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('id',f.id,'interviewId',f.interview_id,'interviewerId',f.interviewer_id,'notes',f.notes,'notesUpdatedAt',f.notes_updated_at,'ratings',coalesce(f.ratings,'{}'::jsonb),'recommendation',f.recommendation,'submittedAt',f.submitted_at,'createdAt',f.created_at,'updatedAt',f.updated_at) END
	FROM interviewer_assignments ia JOIN interviews i ON i.id=ia.interview_id LEFT JOIN interview_feedback f ON f.interview_id=ia.interview_id AND f.interviewer_id=ia.interviewer_id
	WHERE ia.interview_id=$1::uuid AND ia.interviewer_id=$2::uuid AND (ia.company_id IS NOT NULL)=($3='company')`, id, interviewer, kind).Scan(&result)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrInterviewNotFound
	}
	return result, err
}

func (r *InterviewRepository) Rubric(ctx context.Context, id, company, interviewer string) (json.RawMessage, error) {
	var result json.RawMessage
	err := r.pool.QueryRow(ctx, `SELECT coalesce((SELECT jsonb_agg(jsonb_build_object('id','criterion-'||entry.ordinality,'description',entry.item->>'description','amara',entry.item->>'amara') ORDER BY entry.ordinality)
	FROM jsonb_array_elements(i.rubric_snapshot) WITH ORDINALITY entry(item,ordinality)),'[]'::jsonb) FROM interviews i JOIN stage_executions se ON se.id=i.stage_execution_id JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id JOIN applications a ON a.id=pe.application_id JOIN job_postings j ON j.id=a.posting_id
	WHERE i.id=$1::uuid AND (($2<>'' AND j.company_id::text=$2) OR ($3<>'' AND EXISTS(SELECT 1 FROM interviewer_assignments ia WHERE ia.interview_id=i.id AND ia.staff_interviewer_id::text=$3)))`, id, company, interviewer).Scan(&result)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrInterviewNotFound
	}
	return result, err
}

func (r *InterviewRepository) Assignments(ctx context.Context, id, company string) (json.RawMessage, error) {
	var result json.RawMessage
	err := r.pool.QueryRow(ctx, `SELECT coalesce(jsonb_agg(jsonb_build_object('interviewerId',ia.interviewer_id,'name',coalesce(i.name,nullif(co.display_name,''),co.legal_name),'accountType',CASE WHEN ia.company_id IS NOT NULL THEN 'company' ELSE 'interviewer' END,'scorecardStatus',ia.scorecard_status,'availableSlots',ia.available_slots,
		'notes',f.notes,'notesUpdatedAt',f.notes_updated_at,'ratings',coalesce(f.ratings,'{}'::jsonb),'recommendation',f.recommendation,'submittedAt',f.submitted_at,'waiverReason',ia.waiver_reason) ORDER BY ia.interviewer_id),'[]'::jsonb)
	FROM interviewer_assignments ia JOIN interviews iv ON iv.id=ia.interview_id JOIN stage_executions se ON se.id=iv.stage_execution_id JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id JOIN applications a ON a.id=pe.application_id JOIN job_postings j ON j.id=a.posting_id LEFT JOIN interviewers i ON i.id=ia.staff_interviewer_id LEFT JOIN companies co ON co.id=ia.company_id
	LEFT JOIN interview_feedback f ON f.interview_id=ia.interview_id AND f.interviewer_id=ia.interviewer_id
	WHERE iv.id=$1::uuid AND j.company_id=$2::uuid`, id, company).Scan(&result)
	return result, err
}

func (r *InterviewRepository) Waive(ctx context.Context, id, company, interviewer, reason string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE interviewer_assignments ia SET scorecard_status='waived',waived_by=$3::uuid,waived_at=statement_timestamp(),waiver_reason=$4
	FROM interviews i JOIN stage_executions se ON se.id=i.stage_execution_id JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id JOIN applications a ON a.id=pe.application_id JOIN job_postings j ON j.id=a.posting_id
	WHERE ia.interview_id=i.id AND i.id=$1::uuid AND ia.interviewer_id=$2::uuid AND j.company_id=$3::uuid
		AND i.status='completed' AND i.outcome='held' AND ia.scorecard_status='pending' AND btrim($4)<>''`, id, interviewer, company, reason)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrInterviewNotFound
	}
	return nil
}
