package database

import (
	"context"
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
	const fields = `COALESCE(e.rejection_feedback->>'summary', e.rejection_feedback->>'feedback'),
		e.feedback_is_ai_generated, e.feedback_approved_at, e.feedback_released_at,
		md5(jsonb_build_array(e.rejection_feedback, e.feedback_is_ai_generated)::text)`
	err = tx.QueryRow(ctx, `SELECT `+fields+`, p.rejection_feedback_mode
		FROM pipeline_executions e
		JOIN pipeline_versions v ON v.id = e.pipeline_version_id
		JOIN pipelines p ON p.id = v.pipeline_id
		JOIN applications a ON a.id = e.application_id
		JOIN job_postings j ON j.id = a.posting_id AND j.id = p.posting_id
		WHERE e.id = $1::uuid AND j.company_id = $2::uuid AND e.status = 'rejected'
		FOR UPDATE OF e`, executionID, companyID).Scan(
		&result.Feedback, &result.AIGenerated, &result.ApprovedAt, &result.ReleasedAt, &result.Revision, &mode)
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
	}
	if err != nil {
		return RejectionFeedback{}, err
	}
	return result, tx.Commit(ctx)
}
