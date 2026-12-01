package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/CSCE-3701-Amara/amara/internal/integration/email"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("notification not found")

type Repository struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

type Notification struct {
	ID        string          `json:"id"`
	EventType string          `json:"eventType"`
	Title     string          `json:"title"`
	Body      string          `json:"body"`
	ActionURL string          `json:"actionUrl,omitempty"`
	Metadata  json.RawMessage `json:"metadata"`
	CreatedAt time.Time       `json:"createdAt"`
	ReadAt    *time.Time      `json:"readAt"`
}

type Page struct {
	Data        []Notification `json:"data"`
	UnreadCount int64          `json:"unreadCount"`
	Pagination  Pagination     `json:"pagination"`
}

type Pagination struct {
	Limit  int   `json:"limit"`
	Offset int   `json:"offset"`
	Total  int64 `json:"total"`
}

func (r *Repository) List(ctx context.Context, identity ports.Identity, limit, offset int) (Page, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	page := Page{Data: []Notification{}, Pagination: Pagination{Limit: limit, Offset: offset}}
	if err := r.pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE read_at IS NULL)
		FROM notifications WHERE account_type=$1 AND account_id=$2::uuid AND voided_at IS NULL`,
		string(identity.AccountType), identity.AccountID).Scan(&page.Pagination.Total, &page.UnreadCount); err != nil {
		return Page{}, err
	}
	rows, err := r.pool.Query(ctx, `SELECT id::text,event_type,title,body,coalesce(action_url,''),metadata,created_at,read_at
		FROM notifications WHERE account_type=$1 AND account_id=$2::uuid AND voided_at IS NULL
		ORDER BY created_at DESC,id DESC LIMIT $3 OFFSET $4`,
		string(identity.AccountType), identity.AccountID, limit, offset)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var item Notification
		if err := rows.Scan(&item.ID, &item.EventType, &item.Title, &item.Body, &item.ActionURL, &item.Metadata, &item.CreatedAt, &item.ReadAt); err != nil {
			return Page{}, err
		}
		page.Data = append(page.Data, item)
	}
	return page, rows.Err()
}

func (r *Repository) MarkRead(ctx context.Context, identity ports.Identity, id string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE notifications SET read_at=coalesce(read_at,statement_timestamp())
		WHERE id=$1::uuid AND account_type=$2 AND account_id=$3::uuid AND voided_at IS NULL`,
		id, string(identity.AccountType), identity.AccountID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) MarkAllRead(ctx context.Context, identity ports.Identity) error {
	_, err := r.pool.Exec(ctx, `UPDATE notifications SET read_at=statement_timestamp()
		WHERE account_type=$1 AND account_id=$2::uuid AND read_at IS NULL AND voided_at IS NULL`,
		string(identity.AccountType), identity.AccountID)
	return err
}

// Sweep cancels reminders made stale by a deadline change, response, or
// reschedule, then materializes every currently due reminder idempotently.
func (r *Repository) Sweep(ctx context.Context) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, staleReminderSQL); err != nil {
		return fmt.Errorf("cancel stale deadline reminders: %w", err)
	}
	for name, query := range map[string]string{
		"assessment reminders":      assessmentReminderSQL,
		"missed assessment notices": missedAssessmentSQL,
		"interview reminders":       interviewReminderSQL,
		"scorecard reminders":       scorecardReminderSQL,
		"offer reminders":           offerReminderSQL,
		"decision email failures":   failedDecisionEmailSQL,
	} {
		if _, err = tx.Exec(ctx, query); err != nil {
			return fmt.Errorf("queue %s: %w", name, err)
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit notification sweep: %w", err)
	}
	return nil
}

// ExpireOffers applies the offer and application state transition together
// with candidate and hiring-team notices. Row locks make it race safely with
// a candidate response, extension, or withdrawal request.
func (r *Repository) ExpireOffers(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, expireOffersSQL)
	if err != nil {
		return fmt.Errorf("expire pending offers: %w", err)
	}
	return nil
}

type NotificationMailer interface {
	SendBrandedNotification(context.Context, string, string, email.NotificationEmail, string) error
}

// DeliverNext claims one email under a short transaction, sends outside the
// transaction, and persists bounded retry state. A lease recovers a worker
// that stopped between claim and completion.
func (r *Repository) DeliverNext(ctx context.Context, sender NotificationMailer, appURL string) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `UPDATE notifications SET email_status='failed',email_claimed_at=NULL,
		email_last_error=coalesce(email_last_error,'delivery worker lease expired')
		WHERE email_status='sending' AND email_claimed_at < statement_timestamp()-interval '5 minutes' AND email_attempts>=3`)
	if err != nil {
		return false, err
	}
	var item struct {
		ID, Recipient, Subject, EventType, Title, Body, ActionURL string
		Metadata                                                  []byte
		Attempts                                                  int
	}
	err = tx.QueryRow(ctx, `WITH chosen AS (
		SELECT id FROM notifications WHERE voided_at IS NULL AND (
			(email_status='pending' AND email_next_attempt_at <= statement_timestamp()) OR
			(email_status='sending' AND email_claimed_at < statement_timestamp()-interval '5 minutes' AND email_attempts<3))
		ORDER BY coalesce(email_next_attempt_at,created_at),created_at,id
		LIMIT 1 FOR UPDATE SKIP LOCKED
		)
		UPDATE notifications n SET email_status='sending',email_attempts=n.email_attempts+1,
			email_claimed_at=statement_timestamp(),email_next_attempt_at=NULL
		FROM chosen WHERE n.id=chosen.id
		RETURNING n.id::text,n.email_to,n.email_subject,n.event_type,n.title,n.body,coalesce(n.action_url,''),n.metadata,n.email_attempts`,
	).Scan(&item.ID, &item.Recipient, &item.Subject, &item.EventType, &item.Title, &item.Body, &item.ActionURL, &item.Metadata, &item.Attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, tx.Commit(ctx)
	}
	if err != nil {
		return false, err
	}
	if err = tx.Commit(ctx); err != nil {
		return false, err
	}
	content := email.NotificationEmail{Eyebrow: emailEyebrow(item.EventType), Heading: item.Title,
		Intro: item.Body, ActionLabel: "Open in AMARA", ActionPath: item.ActionURL}
	var metadata struct {
		FactLabel   string `json:"factLabel"`
		FactValue   string `json:"factValue"`
		Detail      string `json:"detail"`
		Quote       string `json:"quote"`
		ActionLabel string `json:"actionLabel"`
	}
	if json.Unmarshal(item.Metadata, &metadata) == nil {
		content.FactLabel = metadata.FactLabel
		content.FactValue = metadata.FactValue
		content.Detail = metadata.Detail
		content.Quote = metadata.Quote
		if metadata.ActionLabel != "" {
			content.ActionLabel = metadata.ActionLabel
		}
	}
	if sender == nil {
		err = errors.New("notification email sender is not configured")
	} else {
		err = sender.SendBrandedNotification(ctx, item.Recipient, item.Subject, content, appURL)
	}
	if err != nil {
		state := "pending"
		backoffSeconds := 0
		if item.Attempts >= 3 {
			state = "failed"
		} else if item.Attempts == 1 {
			backoffSeconds = 60
		} else {
			backoffSeconds = 300
		}
		// SMTP relays may echo the envelope recipient in their error response.
		// Keep recipient data and provider response text out of logs and the
		// notification row; the notification ID and attempt remain diagnostic.
		message := "notification email delivery failed"
		_, persistErr := r.pool.Exec(ctx, `UPDATE notifications SET email_status=$2,email_claimed_at=NULL,
			email_next_attempt_at=CASE WHEN $3=0 THEN NULL ELSE statement_timestamp()+make_interval(secs=>$3::double precision) END,
			email_last_error=$4 WHERE id=$1::uuid AND email_status='sending' AND email_attempts=$5`, item.ID, state, backoffSeconds, message, item.Attempts)
		if persistErr != nil {
			return true, fmt.Errorf("notification %s (%s), attempt %d failed and retry state could not be saved: %w", item.ID, item.EventType, item.Attempts, persistErr)
		}
		return true, fmt.Errorf("deliver notification %s (%s), attempt %d: email delivery failed", item.ID, item.EventType, item.Attempts)
	}
	_, err = r.pool.Exec(ctx, `UPDATE notifications SET email_status='sent',email_claimed_at=NULL,
		email_sent_at=statement_timestamp(),email_last_error=NULL WHERE id=$1::uuid AND email_status='sending' AND email_attempts=$2`, item.ID, item.Attempts)
	if err != nil {
		return true, fmt.Errorf("record notification email %s (%s) as sent: %w", item.ID, item.EventType, err)
	}
	return true, nil
}

func emailEyebrow(eventType string) string {
	if index := strings.IndexByte(eventType, '.'); index > 0 {
		return strings.ReplaceAll(strings.TrimSpace(eventType[:index]), "_", " ")
	}
	return "AMARA update"
}

const staleReminderSQL = `
UPDATE notifications n SET voided_at=statement_timestamp(),
 email_status=CASE WHEN n.email_status='pending' THEN 'skipped' ELSE n.email_status END,
 email_claimed_at=CASE WHEN n.email_status='sending' THEN n.email_claimed_at ELSE NULL END,
 email_next_attempt_at=NULL
WHERE n.voided_at IS NULL AND n.event_type IN ('assessment.deadline_reminder','interview.start_reminder','interview.scorecard_reminder','offer.response_reminder')
AND n.email_status<>'sending'
AND CASE n.event_type
 WHEN 'assessment.deadline_reminder' THEN NOT EXISTS (
  SELECT 1 FROM assessment_attempts a WHERE a.id=n.resource_id AND a.status IN ('available','in_progress')
   AND a.deadline::text=n.source_revision AND a.deadline>statement_timestamp())
 WHEN 'interview.start_reminder' THEN NOT EXISTS (
  SELECT 1 FROM interviews i WHERE i.id=n.resource_id AND i.status='confirmed'
   AND i.scheduled_start_at::text=n.source_revision AND i.scheduled_start_at>statement_timestamp())
 WHEN 'interview.scorecard_reminder' THEN NOT EXISTS (
  SELECT 1 FROM interviews i JOIN interviewer_assignments ia ON ia.interview_id=i.id
   WHERE i.id=n.resource_id AND i.status='completed' AND i.outcome='held' AND ia.scorecard_status='pending'
    AND i.updated_at::text=n.source_revision
    AND ((n.account_type='company' AND NOT coalesce((n.metadata->>'assignmentReminder')::boolean,false))
         OR (ia.interviewer_id=n.account_id AND (ia.company_id IS NOT NULL)=(n.account_type='company'))))
 WHEN 'offer.response_reminder' THEN NOT EXISTS (
  SELECT 1 FROM offers o WHERE o.id=n.resource_id AND o.status='pending'
   AND o.response_deadline::text=n.source_revision AND o.response_deadline>statement_timestamp())
 ELSE FALSE END`

const assessmentReminderSQL = `
WITH due AS (
 SELECT a.id,a.candidate_id,a.deadline,a.instance_id,pe.application_id,c.email,c.name,j.title,
  reminder.hours AS hours_left
 FROM assessment_attempts a JOIN candidates c ON c.id=a.candidate_id
 JOIN stage_executions se ON se.id=a.stage_execution_id JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
 JOIN applications ap ON ap.id=pe.application_id JOIN job_postings j ON j.id=ap.posting_id
 CROSS JOIN LATERAL (SELECT x.hours FROM unnest(ARRAY[48,24,12,6,1]) AS x(hours)
  WHERE a.deadline > statement_timestamp() AND a.deadline <= statement_timestamp()+make_interval(hours=>x.hours)
  ORDER BY x.hours LIMIT 1) reminder
 WHERE a.status IN ('available','in_progress') AND pe.status='active' AND se.status IN ('available','in_progress')
), prepared AS (
 SELECT *,deadline::text AS revision,
  to_char(deadline AT TIME ZONE 'UTC','Dy, Mon DD, YYYY HH12:MI AM')||' UTC' AS deadline_text
 FROM due
)
INSERT INTO notifications(account_type,account_id,event_key,event_type,title,body,action_url,metadata,resource_id,source_revision,email_to,email_subject,email_status,email_next_attempt_at)
SELECT 'candidate',candidate_id,'assessment.deadline:'||id::text||':'||revision||':'||hours_left::text,
 'assessment.deadline_reminder','Your assessment deadline is approaching',
 'Your assessment for '||title||' is approaching its deadline. Save and submit your work before the due time shown below.',
 '/candidate/applications/'||application_id::text||'/progress',
 jsonb_build_object('factLabel','Due by','factValue',deadline_text,'detail',title),id,revision,NULLIF(btrim(email),''),
 'Assessment deadline approaching',CASE WHEN email IS NULL OR btrim(email)='' THEN 'skipped' ELSE 'pending' END,
 CASE WHEN email IS NULL OR btrim(email)='' THEN NULL ELSE statement_timestamp() END
FROM prepared ON CONFLICT(event_key) DO NOTHING`

const missedAssessmentSQL = `
WITH missed AS (
 SELECT a.id,a.candidate_id,pe.application_id,
  CASE WHEN coalesce(p.anonymity_enabled,FALSE) AND r.application_id IS NULL
   THEN 'Candidate '||coalesce(pe.anonymous_identifier::text,'pending identity release')
   ELSE coalesce(c.name,'Candidate') END AS candidate_label,
  j.title,j.company_id,co.email company_email
 FROM assessment_attempts a JOIN candidates c ON c.id=a.candidate_id
 JOIN stage_executions se ON se.id=a.stage_execution_id JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
 JOIN applications ap ON ap.id=pe.application_id JOIN job_postings j ON j.id=ap.posting_id JOIN companies co ON co.id=j.company_id
 LEFT JOIN pipeline_versions pv ON pv.id=pe.pipeline_version_id
 LEFT JOIN pipelines p ON p.id=pv.pipeline_id
 LEFT JOIN identity_reveal_records r ON r.application_id=ap.id AND r.candidate_id=ap.cand_id AND r.revealed_by=j.company_id
 WHERE a.status='missed'
), notices AS (
 SELECT 'company'::text account_type,company_id account_id,'assessment.missed:company:'||id::text event_key,
  'assessment.missed'::text event_type,'Assessment deadline missed'::text title,
  candidate_label||' missed the assessment deadline for '||title||'. Their application was automatically rejected after the deadline passed.'::text body,
  '/employer/assessments?application='||application_id::text action_url,jsonb_build_object('factLabel','Role','factValue',title,'detail','The assessment attempt is closed and the application has been rejected by the pipeline.') metadata,
  id resource_id,'missed'::text source_revision,NULLIF(btrim(company_email),'') email_to,'Assessment deadline missed'::text email_subject
 FROM missed
)
INSERT INTO notifications(account_type,account_id,event_key,event_type,title,body,action_url,metadata,resource_id,source_revision,email_to,email_subject,email_status,email_next_attempt_at)
SELECT account_type,account_id,event_key,event_type,title,body,action_url,metadata,resource_id,source_revision,email_to,email_subject,
 CASE WHEN email_to IS NULL OR btrim(email_to)='' THEN 'skipped' ELSE 'pending' END,
 CASE WHEN email_to IS NULL OR btrim(email_to)='' THEN NULL ELSE statement_timestamp() END
FROM notices ON CONFLICT(event_key) DO NOTHING`

const interviewReminderSQL = `
WITH due AS (
 SELECT i.id,i.scheduled_start_at,i.candidate_email,c.email candidate_account_email,a.cand_id,pe.application_id,
  coalesce(nullif(co.display_name,''),co.legal_name) company_name,j.title,reminder.hours
 FROM interviews i JOIN stage_executions se ON se.id=i.stage_execution_id JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
 JOIN applications a ON a.id=pe.application_id JOIN candidates c ON c.id=a.cand_id
 JOIN job_postings j ON j.id=a.posting_id JOIN companies co ON co.id=j.company_id
 CROSS JOIN LATERAL (SELECT x.hours FROM unnest(ARRAY[24,1]) AS x(hours)
  WHERE i.scheduled_start_at>statement_timestamp() AND i.scheduled_start_at<=statement_timestamp()+make_interval(hours=>x.hours)
  ORDER BY x.hours LIMIT 1) reminder
 WHERE i.status='confirmed'
), recipients AS (
 SELECT 'candidate'::text account_type,cand_id account_id,'candidate'::text actor,
  coalesce(nullif(scheduled_start_at::text,''),'') revision, id,scheduled_start_at,application_id,title,hours,
  coalesce(nullif(btrim(candidate_email),''),candidate_account_email) email
 FROM due
 UNION ALL
 SELECT CASE WHEN ia.company_id IS NOT NULL THEN 'company' ELSE 'interviewer' END,
  ia.interviewer_id,'interviewer',d.scheduled_start_at::text,d.id,d.scheduled_start_at,d.application_id,d.title,d.hours,ia.interviewer_email
 FROM due d JOIN interviewer_assignments ia ON ia.interview_id=d.id
)
INSERT INTO notifications(account_type,account_id,event_key,event_type,title,body,action_url,metadata,resource_id,source_revision,email_to,email_subject,email_status,email_next_attempt_at)
SELECT account_type,account_id,'interview.start:'||id::text||':'||revision||':'||hours::text||':'||actor||':'||account_id::text,
 'interview.start_reminder','Your interview is coming up',
 'Your interview for '||title||' is coming up. Open the details for the exact start time and Google Meet link.',
 CASE account_type WHEN 'candidate' THEN '/candidate/interviews/'||id::text
  WHEN 'company' THEN '/employer/interviews' ELSE '/interviewer/interviews' END,
 jsonb_build_object('factLabel','Starts','factValue',to_char(scheduled_start_at AT TIME ZONE 'UTC','Dy, Mon DD, YYYY HH12:MI AM')||' UTC','detail',title),
 id,revision,NULLIF(btrim(email),''),'Interview reminder',CASE WHEN email IS NULL OR btrim(email)='' THEN 'skipped' ELSE 'pending' END,
 CASE WHEN email IS NULL OR btrim(email)='' THEN NULL ELSE statement_timestamp() END
FROM recipients ON CONFLICT(event_key) DO NOTHING`

const scorecardReminderSQL = `
WITH due AS (
 SELECT i.id,i.updated_at,i.scheduled_start_at,a.id application_id,j.title,j.company_id,co.email company_email,
  CASE WHEN i.updated_at<=statement_timestamp()-interval '48 hours' THEN 48 ELSE 24 END AS reminder_hours
 FROM interviews i JOIN stage_executions se ON se.id=i.stage_execution_id JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
 JOIN applications a ON a.id=pe.application_id JOIN job_postings j ON j.id=a.posting_id JOIN companies co ON co.id=j.company_id
 WHERE i.status='completed' AND i.outcome='held' AND i.updated_at<=statement_timestamp()-interval '24 hours'
  AND EXISTS(SELECT 1 FROM interviewer_assignments ia WHERE ia.interview_id=i.id AND ia.scorecard_status='pending')
), recipients AS (
 SELECT CASE WHEN ia.company_id IS NOT NULL THEN 'company' ELSE 'interviewer' END account_type,
  ia.interviewer_id account_id,'interviewer'::text actor,d.id,d.updated_at,d.title,d.application_id,
  d.reminder_hours,ia.interviewer_email email FROM due d JOIN interviewer_assignments ia ON ia.interview_id=d.id
 WHERE ia.scorecard_status='pending'
 UNION ALL
 SELECT 'company',d.company_id,'company',d.id,d.updated_at,d.title,d.application_id,d.reminder_hours,d.company_email
 FROM due d WHERE d.reminder_hours>=48
)
INSERT INTO notifications(account_type,account_id,event_key,event_type,title,body,action_url,metadata,resource_id,source_revision,email_to,email_subject,email_status,email_next_attempt_at)
SELECT account_type,account_id,'interview.scorecard:'||id::text||':'||updated_at::text||':'||actor||':'||account_id::text||':'||reminder_hours::text,
 'interview.scorecard_reminder',CASE WHEN actor='company' THEN 'Interview scorecard needs attention' ELSE 'Your interview scorecard is due' END,
 CASE WHEN actor='company' THEN 'One or more interviewer scorecards for '||title||' remain incomplete 48 hours after the interview.'
  WHEN reminder_hours>=48 THEN 'Your scorecard for '||title||' is still pending 48 hours after the interview. Please submit it now.'
  ELSE 'Please submit your scorecard for '||title||' within 48 hours of the interview.' END,
 CASE WHEN actor='company' THEN '/employer/interviews'
  WHEN account_type='company' THEN '/employer/interviews/'||id::text||'/scorecard'
  ELSE '/interviewer/interviews/'||id::text||'/scorecard' END,
 jsonb_build_object('factLabel','Interview','factValue',title,'detail','Completed '||to_char(updated_at AT TIME ZONE 'UTC','Dy, Mon DD, YYYY HH12:MI AM')||' UTC','assignmentReminder',actor='interviewer'),
 id,updated_at::text,NULLIF(btrim(email),''),'Interview scorecard reminder',CASE WHEN email IS NULL OR btrim(email)='' THEN 'skipped' ELSE 'pending' END,
 CASE WHEN email IS NULL OR btrim(email)='' THEN NULL ELSE statement_timestamp() END
FROM recipients ON CONFLICT(event_key) DO NOTHING`

const offerReminderSQL = `
WITH due AS (
 SELECT o.id,o.response_deadline,o.application_id,o.job_title,o.compensation_summary,a.cand_id,c.email candidate_email,j.company_id,co.email company_email,
  to_char(o.response_deadline AT TIME ZONE 'UTC','Dy, Mon DD, YYYY HH12:MI AM')||' UTC' deadline_text
 FROM offers o JOIN applications a ON a.id=o.application_id JOIN candidates c ON c.id=a.cand_id
 JOIN job_postings j ON j.id=a.posting_id JOIN companies co ON co.id=j.company_id
 WHERE o.status='pending' AND o.response_deadline>statement_timestamp()
  AND o.response_deadline<=statement_timestamp()+interval '24 hours'
)
INSERT INTO notifications(account_type,account_id,event_key,event_type,title,body,action_url,metadata,resource_id,source_revision,email_to,email_subject,email_status,email_next_attempt_at)
SELECT 'candidate',cand_id,'offer.deadline:'||id::text||':'||response_deadline::text,'offer.response_reminder',
 'Your offer response is due soon','Review the offer for '||job_title||' and respond before the deadline.',
 '/candidate/offers/'||id::text,jsonb_build_object('factLabel','Respond by','factValue',deadline_text,'detail',compensation_summary),
 id,response_deadline::text,NULLIF(btrim(candidate_email),''),'Offer response deadline',CASE WHEN candidate_email IS NULL OR btrim(candidate_email)='' THEN 'skipped' ELSE 'pending' END,
 CASE WHEN candidate_email IS NULL OR btrim(candidate_email)='' THEN NULL ELSE statement_timestamp() END
FROM due ON CONFLICT(event_key) DO NOTHING`

const expireOffersSQL = `
WITH due AS (
 SELECT o.id FROM offers o JOIN applications a ON a.id=o.application_id
 WHERE o.status='pending' AND o.response_deadline<=statement_timestamp()
 ORDER BY o.response_deadline,o.id LIMIT 100 FOR UPDATE OF a SKIP LOCKED
), expired AS (
 UPDATE offers o SET status='expired',updated_at=statement_timestamp()
 FROM due WHERE o.id=due.id AND o.status='pending' AND o.response_deadline<=statement_timestamp()
 RETURNING o.id,o.application_id,o.job_title,o.response_deadline,o.compensation_summary
), updated AS (
 UPDATE applications a SET status='offer_expired',updated_at=statement_timestamp()
 FROM expired e WHERE a.id=e.application_id AND a.status='offer_pending'
 RETURNING a.id
), recipients AS (
 SELECT e.id,e.application_id,e.job_title,e.compensation_summary,a.cand_id,c.email candidate_email,j.company_id,co.email company_email
 FROM expired e JOIN applications a ON a.id=e.application_id JOIN candidates c ON c.id=a.cand_id
 JOIN job_postings j ON j.id=a.posting_id JOIN companies co ON co.id=j.company_id
), notices AS (
 SELECT 'candidate'::text account_type,cand_id account_id,'offer.expired:candidate:'||id::text||':expired' event_key,
  'offer.expired'::text event_type,'Your offer has expired'::text title,'The response deadline for your offer for '||job_title||' has passed.'::text body,
  '/candidate/offers/'||id::text action_url,jsonb_build_object('factLabel','Role','factValue',job_title,'detail',compensation_summary) metadata,
  id resource_id,'expired'::text source_revision,NULLIF(btrim(candidate_email),'') email_to,'Offer response deadline passed'::text email_subject FROM recipients
 UNION ALL
 SELECT 'company',company_id,'offer.expired:company:'||id::text||':expired','offer.expired','Offer response deadline passed',
  'The candidate did not respond to the offer for '||job_title||' before the deadline. The application is now marked Offer Expired.',
  '/employer/offers/'||id::text,jsonb_build_object('factLabel','Role','factValue',job_title,'detail',compensation_summary),
  id,'expired',NULLIF(btrim(company_email),''),'Offer response deadline passed' FROM recipients
)
INSERT INTO notifications(account_type,account_id,event_key,event_type,title,body,action_url,metadata,resource_id,source_revision,email_to,email_subject,email_status,email_next_attempt_at)
SELECT account_type,account_id,event_key,event_type,title,body,action_url,metadata,resource_id,source_revision,email_to,email_subject,
 CASE WHEN email_to IS NULL OR btrim(email_to)='' THEN 'skipped' ELSE 'pending' END,
 CASE WHEN email_to IS NULL OR btrim(email_to)='' THEN NULL ELSE statement_timestamp() END
FROM notices ON CONFLICT(event_key) DO NOTHING`
