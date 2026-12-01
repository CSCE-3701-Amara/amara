package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/invw/ports"
	"github.com/jackc/pgx/v5"
)

var (
	ErrAssessmentAIConsentRequired = errors.New("candidate AI review consent is required")
	ErrAssessmentAIReviewNotReady  = errors.New("assessment response is not eligible for AI review")
	ErrAssessmentAIReviewConflict  = errors.New("AI review changed or is no longer available")
)

type AssessmentAIReviewJob struct {
	ID                     string          `json:"id"`
	AttemptID              string          `json:"attemptId"`
	QuestionID             string          `json:"questionId"`
	Status                 string          `json:"status"`
	AttemptCount           int             `json:"attemptCount"`
	Observations           json.RawMessage `json:"observations"`
	CandidateFeedbackDraft string          `json:"candidateFeedbackDraft"`
	LastErrorCode          string          `json:"lastErrorCode,omitempty"`
	CreatedAt              time.Time       `json:"createdAt"`
	UpdatedAt              time.Time       `json:"updatedAt"`
	CompletedAt            *time.Time      `json:"completedAt,omitempty"`
}

type AssessmentAIReviewSource struct {
	JobID        string
	AttemptID    string
	QuestionID   string
	AttemptCount int
	Request      ports.ResponseReviewRequest
}

type AssessmentAIFeedbackDraft struct {
	AttemptID           string    `json:"attemptId"`
	AnonymousIdentifier string    `json:"anonymousIdentifier"`
	Draft               string    `json:"draft"`
	CanRelease          bool      `json:"canRelease"`
	UpdatedAt           time.Time `json:"updatedAt"`
}

const assessmentAIReviewColumns = `id::text,attempt_id::text,question_id::text,status,attempt_count,
	observations,candidate_feedback_draft,coalesce(last_error_code,''),created_at,updated_at,completed_at`

const assessmentAIReviewColumnsForJob = `j.id::text,j.attempt_id::text,j.question_id::text,j.status,j.attempt_count,
	j.observations,j.candidate_feedback_draft,coalesce(j.last_error_code,''),j.created_at,j.updated_at,j.completed_at`

func scanAssessmentAIReview(row pgx.Row) (AssessmentAIReviewJob, error) {
	var job AssessmentAIReviewJob
	err := row.Scan(&job.ID, &job.AttemptID, &job.QuestionID, &job.Status, &job.AttemptCount,
		&job.Observations, &job.CandidateFeedbackDraft, &job.LastErrorCode, &job.CreatedAt, &job.UpdatedAt, &job.CompletedAt)
	return job, err
}

// QueueAssessmentAIReview checks consent, tenant ownership, assignment, stage
// state, answer type, and response size in the same transaction as the enqueue.
func (r *AssessmentRepository) QueueAssessmentAIReview(ctx context.Context, attempt, question, company, reviewer string) (AssessmentAIReviewJob, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return AssessmentAIReviewJob{}, err
	}
	defer tx.Rollback(ctx)
	var consent, eligible bool
	err = tx.QueryRow(ctx, `
		SELECT a.ai_assistance_consent_at IS NOT NULL,
			(a.submitted_at IS NOT NULL
			 AND a.status IN ('submitted','pending_grading','scored')
			 AND pe.status IN ('active','completed','rejected')
			 AND se.status IN ('in_progress','pending_grading','held','passed','rejected')
			 AND q.question->>'format' IN ('short_text','long_text','code')
			 AND CASE q.question->>'format'
				WHEN 'short_text' THEN jsonb_typeof(a.saved_responses->q.id::text)='string'
					AND length(btrim(a.saved_responses->>q.id::text)) BETWEEN 1 AND 20000
				WHEN 'long_text' THEN jsonb_typeof(a.saved_responses->q.id::text)='string'
					AND length(btrim(a.saved_responses->>q.id::text)) BETWEEN 1 AND 20000
				WHEN 'code' THEN jsonb_typeof(a.saved_responses->q.id::text)='object'
					AND jsonb_typeof(a.saved_responses->q.id::text->'code')='string'
					AND length(btrim(a.saved_responses->q.id::text->>'code')) BETWEEN 1 AND 20000
					AND jsonb_typeof(a.saved_responses->q.id::text->'language')='string'
				ELSE false END
			 AND coalesce(jsonb_array_length(q.question->'evaluation_criteria'),0) <= 8)
		FROM assessment_attempts a
		JOIN stage_executions se ON se.id=a.stage_execution_id
		JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
		JOIN applications app ON app.id=pe.application_id
		JOIN job_postings j ON j.id=app.posting_id
		CROSS JOIN LATERAL (`+snapshotQuestions+`) q
		WHERE a.id=$1::uuid AND q.id=$2::uuid AND j.company_id=$3::uuid
			AND ($4='' OR (EXISTS(SELECT 1 FROM interviewers reviewer
                WHERE reviewer.id::text=$4 AND reviewer.company_id=j.company_id
                    AND reviewer.account_status='active' AND reviewer.deleted_at IS NULL AND reviewer.deactivated_at IS NULL)
                AND coalesce((SELECT CASE WHEN qra.attempt_id IS NOT NULL THEN qra.interviewer_id::text=$4
                    ELSE ra.interviewer_id::text=$4 END
                    FROM (SELECT 1) singleton
                    LEFT JOIN assessment_question_review_assignments qra ON qra.attempt_id=a.id AND qra.question_id=q.id AND qra.company_id=j.company_id
                    LEFT JOIN assessment_review_assignments ra ON ra.attempt_id=a.id AND ra.company_id=j.company_id),false)))
		FOR UPDATE OF a`, attempt, question, company, reviewer).Scan(&consent, &eligible)
	if err != nil {
		return AssessmentAIReviewJob{}, err
	}
	if !consent {
		return AssessmentAIReviewJob{}, ErrAssessmentAIConsentRequired
	}
	if !eligible {
		return AssessmentAIReviewJob{}, ErrAssessmentAIReviewNotReady
	}
	requesterType, requesterID := "company", company
	if reviewer != "" {
		requesterType, requesterID = "interviewer", reviewer
	}
	job, err := scanAssessmentAIReview(tx.QueryRow(ctx, `
		INSERT INTO assessment_ai_review_jobs (attempt_id,question_id,company_id,requested_by_account_type,requested_by_account_id)
		SELECT a.id,q.id,j.company_id,$4::text,$5::uuid FROM assessment_attempts a
		JOIN stage_executions se ON se.id=a.stage_execution_id
		JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
		JOIN applications app ON app.id=pe.application_id
		JOIN job_postings j ON j.id=app.posting_id
		CROSS JOIN LATERAL (`+snapshotQuestions+`) q
		WHERE a.id=$1::uuid AND q.id=$2::uuid AND j.company_id=$3::uuid
		ON CONFLICT (attempt_id,question_id) DO UPDATE SET
			status=CASE WHEN assessment_ai_review_jobs.status='failed' THEN 'queued' ELSE assessment_ai_review_jobs.status END,
			attempt_count=CASE WHEN assessment_ai_review_jobs.status='failed' THEN 0 ELSE assessment_ai_review_jobs.attempt_count END,
			next_attempt_at=CASE WHEN assessment_ai_review_jobs.status='failed' THEN statement_timestamp() ELSE assessment_ai_review_jobs.next_attempt_at END,
			lease_until=CASE WHEN assessment_ai_review_jobs.status='failed' THEN NULL ELSE assessment_ai_review_jobs.lease_until END,
			observations=CASE WHEN assessment_ai_review_jobs.status='failed' THEN '[]'::jsonb ELSE assessment_ai_review_jobs.observations END,
			candidate_feedback_draft=CASE WHEN assessment_ai_review_jobs.status='failed' THEN '' ELSE assessment_ai_review_jobs.candidate_feedback_draft END,
			last_error_code=CASE WHEN assessment_ai_review_jobs.status='failed' THEN NULL ELSE assessment_ai_review_jobs.last_error_code END,
			completed_at=CASE WHEN assessment_ai_review_jobs.status='failed' THEN NULL ELSE assessment_ai_review_jobs.completed_at END,
			requested_by_account_type=CASE WHEN assessment_ai_review_jobs.status='failed' THEN EXCLUDED.requested_by_account_type ELSE assessment_ai_review_jobs.requested_by_account_type END,
			requested_by_account_id=CASE WHEN assessment_ai_review_jobs.status='failed' THEN EXCLUDED.requested_by_account_id ELSE assessment_ai_review_jobs.requested_by_account_id END,
			updated_at=CASE WHEN assessment_ai_review_jobs.status='failed' THEN statement_timestamp() ELSE assessment_ai_review_jobs.updated_at END
		RETURNING `+assessmentAIReviewColumns, attempt, question, company, requesterType, requesterID))
	if err != nil {
		return AssessmentAIReviewJob{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AssessmentAIReviewJob{}, err
	}
	return job, nil
}

func (r *AssessmentRepository) AssessmentAIReviewsForAttempt(ctx context.Context, attempt, company, reviewer string) ([]AssessmentAIReviewJob, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+assessmentAIReviewColumnsForJob+`
		FROM assessment_ai_review_jobs j
		JOIN assessment_attempts a ON a.id=j.attempt_id
		JOIN stage_executions se ON se.id=a.stage_execution_id
		JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
		JOIN applications app ON app.id=pe.application_id
		JOIN job_postings posting ON posting.id=app.posting_id
		WHERE j.attempt_id=$1::uuid AND j.company_id=$2::uuid AND posting.company_id=$2::uuid
			AND ($3='' OR (EXISTS(SELECT 1 FROM interviewers reviewer
                WHERE reviewer.id::text=$3 AND reviewer.company_id=posting.company_id
                    AND reviewer.account_status='active' AND reviewer.deleted_at IS NULL AND reviewer.deactivated_at IS NULL)
                AND coalesce((SELECT CASE WHEN qra.attempt_id IS NOT NULL THEN qra.interviewer_id::text=$3
                    ELSE ra.interviewer_id::text=$3 END
                    FROM (SELECT 1) singleton
                    LEFT JOIN assessment_question_review_assignments qra ON qra.attempt_id=a.id AND qra.question_id=j.question_id AND qra.company_id=posting.company_id
                    LEFT JOIN assessment_review_assignments ra ON ra.attempt_id=a.id AND ra.company_id=posting.company_id),false)))
		ORDER BY j.created_at,j.question_id`, attempt, company, reviewer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]AssessmentAIReviewJob, 0)
	for rows.Next() {
		job, err := scanAssessmentAIReview(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, job)
	}
	return result, rows.Err()
}

func (r *AssessmentRepository) SaveAssessmentAIFeedbackDraft(ctx context.Context, attempt, company, reviewer, draft string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE assessment_ai_feedback_drafts d
		SET candidate_feedback_draft=$4,human_edited_at=statement_timestamp(),updated_at=statement_timestamp()
		FROM assessment_attempts a
		JOIN stage_executions se ON se.id=a.stage_execution_id
		JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
		JOIN applications app ON app.id=pe.application_id
		JOIN job_postings posting ON posting.id=app.posting_id
		WHERE d.attempt_id=a.id AND a.id=$1::uuid AND d.company_id=$2::uuid AND posting.company_id=$2::uuid
			AND EXISTS(SELECT 1 FROM assessment_ai_review_jobs job WHERE job.attempt_id=a.id AND job.status='completed')
			AND NOT EXISTS(SELECT 1 FROM assessment_results result JOIN assessment_instances i ON i.id=result.instance_id
				WHERE i.id=a.instance_id AND result.is_disclosed IS TRUE)
			AND ($3='' OR (EXISTS(SELECT 1 FROM interviewers reviewer
                WHERE reviewer.id::text=$3 AND reviewer.company_id=posting.company_id
                    AND reviewer.account_status='active' AND reviewer.deleted_at IS NULL AND reviewer.deactivated_at IS NULL)
                AND cardinality(d.source_job_ids)>0
                AND NOT EXISTS(SELECT 1 FROM assessment_ai_review_jobs job
                    LEFT JOIN assessment_question_review_assignments qra ON qra.attempt_id=a.id AND qra.question_id=job.question_id AND qra.company_id=posting.company_id
                    LEFT JOIN assessment_review_assignments ra ON ra.attempt_id=a.id AND ra.company_id=posting.company_id
                    WHERE job.id=ANY(d.source_job_ids)
                        AND NOT coalesce(CASE WHEN qra.attempt_id IS NOT NULL THEN qra.interviewer_id::text=$3
                            ELSE ra.interviewer_id::text=$3 END,false))))`,
		attempt, company, reviewer, draft)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrAssessmentAIReviewConflict
	}
	return nil
}

func (r *AssessmentRepository) AssessmentAIFeedbackDraft(ctx context.Context, attempt, company, reviewer string) (AssessmentAIFeedbackDraft, error) {
	var draft AssessmentAIFeedbackDraft
	err := r.pool.QueryRow(ctx, `
		SELECT d.attempt_id::text,pe.anonymous_identifier::text,d.candidate_feedback_draft,d.updated_at
		FROM assessment_ai_feedback_drafts d
		JOIN assessment_attempts a ON a.id=d.attempt_id
		JOIN stage_executions se ON se.id=a.stage_execution_id
		JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
		JOIN applications app ON app.id=pe.application_id
		JOIN job_postings posting ON posting.id=app.posting_id
		WHERE d.attempt_id=$1::uuid AND d.company_id=$2::uuid AND posting.company_id=$2::uuid
			AND ($3='' OR (EXISTS(SELECT 1 FROM interviewers reviewer
                WHERE reviewer.id::text=$3 AND reviewer.company_id=posting.company_id
                    AND reviewer.account_status='active' AND reviewer.deleted_at IS NULL AND reviewer.deactivated_at IS NULL)
                AND cardinality(d.source_job_ids)>0
                AND NOT EXISTS(SELECT 1 FROM assessment_ai_review_jobs job
                    LEFT JOIN assessment_question_review_assignments qra ON qra.attempt_id=a.id AND qra.question_id=job.question_id AND qra.company_id=posting.company_id
                    LEFT JOIN assessment_review_assignments ra ON ra.attempt_id=a.id AND ra.company_id=posting.company_id
                    WHERE job.id=ANY(d.source_job_ids)
                        AND NOT coalesce(CASE WHEN qra.attempt_id IS NOT NULL THEN qra.interviewer_id::text=$3
                            ELSE ra.interviewer_id::text=$3 END,false))))`,
		attempt, company, reviewer).Scan(&draft.AttemptID, &draft.AnonymousIdentifier, &draft.Draft, &draft.UpdatedAt)
	if err != nil {
		return AssessmentAIFeedbackDraft{}, err
	}
	return draft, nil
}

func (r *AssessmentRepository) PendingAssessmentAIFeedbackDrafts(ctx context.Context, company string, limit, offset int) ([]AssessmentAIFeedbackDraft, error) {
	if limit < 1 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := r.pool.Query(ctx, `
		SELECT d.attempt_id::text,pe.anonymous_identifier::text,d.candidate_feedback_draft,
			(draft_result.is_disclosed IS NOT TRUE AND a.status='scored' AND a.evaluated_at IS NOT NULL
				AND se.status IN ('passed','rejected') AND draft_result.passed=(se.status='passed')),
			d.updated_at
		FROM assessment_ai_feedback_drafts d
		JOIN assessment_attempts a ON a.id=d.attempt_id
		JOIN stage_executions se ON se.id=a.stage_execution_id
		JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
		JOIN applications app ON app.id=pe.application_id
		JOIN job_postings posting ON posting.id=app.posting_id
		LEFT JOIN assessment_results draft_result ON draft_result.instance_id=a.instance_id
		WHERE d.company_id=$1::uuid AND posting.company_id=$1::uuid
			AND d.candidate_feedback_draft <> ''
			AND draft_result.is_disclosed IS NOT TRUE
		ORDER BY d.updated_at DESC,d.attempt_id
		LIMIT $2 OFFSET $3`, company, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]AssessmentAIFeedbackDraft, 0)
	for rows.Next() {
		var item AssessmentAIFeedbackDraft
		if err := rows.Scan(&item.AttemptID, &item.AnonymousIdentifier, &item.Draft, &item.CanRelease, &item.UpdatedAt); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (r *AssessmentRepository) ClaimNextAssessmentAIReview(ctx context.Context) (AssessmentAIReviewSource, bool, error) {
	var source AssessmentAIReviewSource
	var prompt string
	var criteriaRaw, responseRaw, evidenceRaw []byte
	err := r.pool.QueryRow(ctx, `
		WITH stale AS (
			UPDATE assessment_ai_review_jobs j SET status='failed',lease_until=NULL,
				last_error_code='review_no_longer_eligible',updated_at=statement_timestamp()
			FROM assessment_attempts a
			JOIN stage_executions se ON se.id=a.stage_execution_id
			JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
			WHERE j.attempt_id=a.id AND j.status IN ('queued','processing') AND j.attempt_count<3
				AND (a.ai_assistance_consent_at IS NULL OR a.submitted_at IS NULL
					OR a.status NOT IN ('submitted','pending_grading','scored')
					OR pe.status NOT IN ('active','completed','rejected')
					OR se.status NOT IN ('in_progress','pending_grading','held','passed','rejected'))
			RETURNING j.id
		), expired AS (
			UPDATE assessment_ai_review_jobs SET status='failed',lease_until=NULL,
				last_error_code='worker_lease_expired',updated_at=statement_timestamp()
			WHERE status='processing' AND lease_until<=statement_timestamp() AND attempt_count>=3
			RETURNING id
		), next AS (
			SELECT j.id
			FROM assessment_ai_review_jobs j
			JOIN assessment_attempts a ON a.id=j.attempt_id
			JOIN stage_executions se ON se.id=a.stage_execution_id
			JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
			CROSS JOIN LATERAL (`+snapshotQuestions+`) q
			WHERE q.id=j.question_id AND a.ai_assistance_consent_at IS NOT NULL
				AND a.submitted_at IS NOT NULL AND a.status IN ('submitted','pending_grading','scored')
				AND pe.status IN ('active','completed','rejected')
				AND se.status IN ('in_progress','pending_grading','held','passed','rejected')
				AND j.attempt_count<3 AND (
					(j.status='queued' AND j.next_attempt_at<=statement_timestamp()) OR
					(j.status='processing' AND j.lease_until<=statement_timestamp()))
			ORDER BY j.next_attempt_at,j.created_at,j.id
			LIMIT 1 FOR UPDATE OF j SKIP LOCKED
		), claimed AS (
			UPDATE assessment_ai_review_jobs j SET status='processing',
				attempt_count=j.attempt_count+1,lease_until=statement_timestamp()+interval '2 minutes',
				updated_at=statement_timestamp()
			FROM next WHERE j.id=next.id
			RETURNING j.id,j.attempt_id,j.question_id,j.attempt_count
		)
		SELECT claimed.id::text,claimed.attempt_id::text,claimed.question_id::text,claimed.attempt_count,
			q.question->>'prompt',coalesce(q.question->'evaluation_criteria','[]'::jsonb),
			a.saved_responses->q.id::text,
			CASE WHEN q.question->>'format'='code' THEN coalesce((
				SELECT jsonb_build_object('passedCases',evidence->'passedCases','totalCases',evidence->'totalCases')
				FROM jsonb_array_elements(coalesce(a.final_evidence,'[]'::jsonb)) evidence
				WHERE evidence->>'questionId'=q.id::text LIMIT 1), '{}'::jsonb) ELSE '{}'::jsonb END
		FROM claimed JOIN assessment_attempts a ON a.id=claimed.attempt_id
		CROSS JOIN LATERAL (`+snapshotQuestions+`) q
		WHERE q.id=claimed.question_id`,
	).Scan(&source.JobID, &source.AttemptID, &source.QuestionID, &source.AttemptCount,
		&prompt, &criteriaRaw, &responseRaw, &evidenceRaw)
	if errors.Is(err, pgx.ErrNoRows) {
		return AssessmentAIReviewSource{}, false, nil
	}
	if err != nil {
		return AssessmentAIReviewSource{}, false, err
	}
	var criteria []string
	if err := json.Unmarshal(criteriaRaw, &criteria); err != nil {
		return source, true, fmt.Errorf("decode assessment AI criteria: %w", err)
	}
	if len(criteria) == 0 {
		criteria = []string{"Evidence relevant to the question", "Clarity and completeness of the response"}
	}
	if len(criteria) > 8 {
		return source, true, errors.New("assessment AI review has too many criteria")
	}
	var rawResponse any
	if err := json.Unmarshal(responseRaw, &rawResponse); err != nil {
		return source, true, errors.New("assessment AI review response is malformed")
	}
	var response string
	switch value := rawResponse.(type) {
	case string:
		response = value
	case map[string]any:
		code, _ := value["code"].(string)
		language, _ := value["language"].(string)
		if code == "" || language == "" {
			return source, true, errors.New("assessment AI code response is incomplete")
		}
		response = "Language: " + language + "\nCode:\n" + code
	default:
		return source, true, errors.New("assessment AI review response type is unsupported")
	}
	if strings.TrimSpace(prompt) == "" || len([]rune(response)) > 22000 {
		return source, true, errors.New("assessment AI review input is outside the supported size")
	}
	source.Request = ports.ResponseReviewRequest{
		SchemaVersion: "v1", Question: prompt, Response: response,
		Criteria: criteria, ExecutionEvidence: string(evidenceRaw),
	}
	return source, true, nil
}

func (r *AssessmentRepository) CompleteAssessmentAIReview(ctx context.Context, source AssessmentAIReviewSource, result ports.ResponseReviewResult) error {
	observations, err := json.Marshal(result.Observations)
	if err != nil {
		return err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `
		UPDATE assessment_ai_review_jobs j SET status='completed',lease_until=NULL,
			observations=$2::jsonb,candidate_feedback_draft=$3,last_error_code=NULL,
			completed_at=statement_timestamp(),updated_at=statement_timestamp()
		FROM assessment_attempts a JOIN stage_executions se ON se.id=a.stage_execution_id
		JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
		WHERE j.id=$1::uuid AND j.attempt_id=a.id AND j.status='processing'
			AND j.attempt_count=$4 AND j.lease_until>statement_timestamp()
			AND a.ai_assistance_consent_at IS NOT NULL AND a.submitted_at IS NOT NULL
			AND a.status IN ('submitted','pending_grading','scored')
			AND pe.status IN ('active','completed','rejected')
			AND se.status IN ('in_progress','pending_grading','held','passed','rejected')`,
		source.JobID, observations, result.CandidateFeedbackDraft, source.AttemptCount)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrAssessmentAIReviewConflict
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO assessment_ai_feedback_drafts(attempt_id,company_id,candidate_feedback_draft,source_job_ids)
		SELECT j.attempt_id,j.company_id,$2,ARRAY[j.id]
		FROM assessment_ai_review_jobs j WHERE j.id=$1::uuid AND j.status='completed'
		ON CONFLICT (attempt_id) DO UPDATE SET
			candidate_feedback_draft=CASE
				WHEN $1=ANY(assessment_ai_feedback_drafts.source_job_ids)
					OR assessment_ai_feedback_drafts.human_edited_at IS NOT NULL
					OR $2='' THEN assessment_ai_feedback_drafts.candidate_feedback_draft
				WHEN assessment_ai_feedback_drafts.candidate_feedback_draft='' THEN $2
				WHEN length(assessment_ai_feedback_drafts.candidate_feedback_draft)+2+length($2)<=5000
					THEN assessment_ai_feedback_drafts.candidate_feedback_draft||chr(10)||chr(10)||$2
				ELSE assessment_ai_feedback_drafts.candidate_feedback_draft END,
			source_job_ids=CASE WHEN $1=ANY(assessment_ai_feedback_drafts.source_job_ids)
				THEN assessment_ai_feedback_drafts.source_job_ids
				ELSE array_append(assessment_ai_feedback_drafts.source_job_ids,$1::uuid) END,
			updated_at=statement_timestamp()`, source.JobID, result.CandidateFeedbackDraft)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO notifications (
			account_type,account_id,event_key,event_type,title,body,action_url,metadata,
			resource_id,source_revision,email_to,email_subject,email_status,email_next_attempt_at
		)
		SELECT j.requested_by_account_type,j.requested_by_account_id,
			'assessment.ai_review_ready:'||j.id::text,'assessment.ai_review_ready',
			'AI assessment review is ready',
			'The AI-assisted review for an assessment response is ready. Review its observations and decide what to use.',
			CASE j.requested_by_account_type
				WHEN 'interviewer' THEN '/interviewer/grading'
				ELSE '/employer/grading'
			END,
			jsonb_build_object(
				'factLabel','Role','factValue',posting.title,
				'detail','AI observations are private to your hiring team. Review them before using any suggestion.'
			),
			j.attempt_id,j.completed_at::text,recipient.email,
			'AI assessment review is ready',
			CASE WHEN recipient.email IS NULL THEN 'skipped' ELSE 'pending' END,
			CASE WHEN recipient.email IS NULL THEN NULL ELSE statement_timestamp() END
		FROM assessment_ai_review_jobs j
		JOIN assessment_attempts a ON a.id=j.attempt_id
		JOIN stage_executions se ON se.id=a.stage_execution_id
		JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
		JOIN applications app ON app.id=pe.application_id
		JOIN job_postings posting ON posting.id=app.posting_id
		LEFT JOIN companies company_recipient ON j.requested_by_account_type='company'
			AND company_recipient.id=j.requested_by_account_id
		LEFT JOIN interviewers interviewer_recipient ON j.requested_by_account_type='interviewer'
			AND interviewer_recipient.id=j.requested_by_account_id
		CROSS JOIN LATERAL (
			SELECT NULLIF(btrim(CASE j.requested_by_account_type
				WHEN 'interviewer' THEN interviewer_recipient.email
				ELSE company_recipient.email
			END),'') AS email
		) recipient
		WHERE j.id=$1::uuid AND j.status='completed'
		ON CONFLICT (event_key) DO NOTHING`, source.JobID)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *AssessmentRepository) FailAssessmentAIReview(ctx context.Context, jobID, errorCode string, retryable bool) error {
	if errorCode == "" || len(errorCode) > 80 {
		errorCode = "provider_error"
	}
	_, err := r.pool.Exec(ctx, `
		UPDATE assessment_ai_review_jobs SET
			status=CASE WHEN $3 AND attempt_count<3 THEN 'queued' ELSE 'failed' END,
			lease_until=NULL,
			next_attempt_at=CASE WHEN $3 AND attempt_count<3 THEN statement_timestamp()+
				make_interval(secs=>LEAST(300,(15*power(2,GREATEST(attempt_count-1,0)))::int))
				ELSE next_attempt_at END,
			last_error_code=$2,updated_at=statement_timestamp()
		WHERE id=$1::uuid AND status='processing'`, jobID, errorCode, retryable)
	if err != nil {
		return err
	}
	return nil
}
