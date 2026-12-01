package database

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

type RejectionFeedback struct {
	Feedback    *string    `json:"feedback"`
	AIGenerated bool       `json:"feedbackIsAiGenerated"`
	ApprovedAt  *time.Time `json:"approvedAt"`
	Revision    string     `json:"revision"`
	ReleasedAt  *time.Time `json:"releasedAt"`
}

func (r *AssessmentRepository) RejectionFeedback(ctx context.Context, companyID, executionID string, draft *string, expectedRevision *string) (RejectionFeedback, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return RejectionFeedback{}, err
	}
	defer tx.Rollback(ctx)

	var result RejectionFeedback
	var mode string
	var applicationID, candidateID, candidateEmail, postingTitle string
	const fields = `COALESCE(e.rejection_feedback->>'summary', e.rejection_feedback->>'feedback'),
		e.feedback_is_ai_generated, e.feedback_approved_at, e.feedback_released_at,
		md5(jsonb_build_array(e.rejection_feedback, e.feedback_is_ai_generated)::text)`
	err = tx.QueryRow(ctx, `SELECT `+fields+`, p.rejection_feedback_mode,
		a.id::text,a.cand_id::text,coalesce(c.email,''),j.title
		FROM pipeline_executions e
		JOIN pipeline_versions v ON v.id = e.pipeline_version_id
		JOIN pipelines p ON p.id = v.pipeline_id
		JOIN applications a ON a.id = e.application_id
		JOIN candidates c ON c.id=a.cand_id
		JOIN job_postings j ON j.id = a.posting_id AND j.id = p.posting_id
		WHERE e.id = $1::uuid AND j.company_id = $2::uuid AND e.status = 'rejected'
		FOR UPDATE OF e`, executionID, companyID).Scan(
		&result.Feedback, &result.AIGenerated, &result.ApprovedAt, &result.ReleasedAt, &result.Revision, &mode,
		&applicationID, &candidateID, &candidateEmail, &postingTitle)
	if err != nil {
		return RejectionFeedback{}, err
	}

	switch {
	case draft != nil:
		if result.ReleasedAt != nil || mode == "ai" {
			return RejectionFeedback{}, fmt.Errorf("%w: this feedback cannot be edited", ErrAssessmentConflict)
		}
		err = tx.QueryRow(ctx, `UPDATE pipeline_executions e
			SET rejection_feedback = jsonb_build_object('summary', $2::text),
			    feedback_is_ai_generated = FALSE, feedback_approved_at = NULL, updated_at = now()
			WHERE e.id = $1::uuid RETURNING `+fields, executionID, *draft).
			Scan(&result.Feedback, &result.AIGenerated, &result.ApprovedAt, &result.ReleasedAt, &result.Revision)
	case expectedRevision != nil && *expectedRevision != result.Revision:
		return RejectionFeedback{}, fmt.Errorf("%w: feedback changed; reload and review the latest draft", ErrAssessmentConflict)
	case expectedRevision != nil && result.ReleasedAt == nil:
		if result.Feedback == nil || *result.Feedback == "" ||
			(mode == "human" && result.AIGenerated) || mode == "ai" {
			return RejectionFeedback{}, fmt.Errorf("%w: the configured mode has no feedback ready for approval", ErrAssessmentConflict)
		}
		err = tx.QueryRow(ctx, `UPDATE pipeline_executions e
			SET feedback_approved_at = now(), feedback_released_at = now(), updated_at = now()
			WHERE e.id = $1::uuid RETURNING `+fields, executionID).
			Scan(&result.Feedback, &result.AIGenerated, &result.ApprovedAt, &result.ReleasedAt, &result.Revision)
		if err == nil {
			body := "Your rejection feedback for " + postingTitle + " is available."
			metadata, marshalErr := json.Marshal(map[string]any{"aiGenerated": result.AIGenerated, "applicationId": applicationID})
			if marshalErr != nil {
				return RejectionFeedback{}, marshalErr
			}
			_, err = tx.Exec(ctx, `INSERT INTO notifications(account_type,account_id,event_key,event_type,title,body,action_url,metadata,
				resource_id,source_revision,email_to,email_subject,email_status,email_next_attempt_at)
				VALUES('candidate',$1::uuid,$2,'pipeline.rejection_feedback.released','Rejection feedback is ready',$3,$4,$5::jsonb,
				$6::uuid,$7,NULLIF(btrim($8),''),'Rejection feedback is ready',
				CASE WHEN NULLIF(btrim($8),'') IS NULL THEN 'skipped' ELSE 'pending' END,
				CASE WHEN NULLIF(btrim($8),'') IS NULL THEN NULL ELSE statement_timestamp() END)
				ON CONFLICT(event_key) DO NOTHING`, candidateID, "pipeline.rejection-feedback:"+executionID+":released", body,
				"/candidate/applications/"+applicationID+"/progress", metadata, executionID, result.Revision, candidateEmail)
		}
	}
	if err != nil {
		return RejectionFeedback{}, err
	}
	return result, tx.Commit(ctx)
}
