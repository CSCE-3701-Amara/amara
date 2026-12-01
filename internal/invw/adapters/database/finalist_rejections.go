package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

var (
	ErrFinalistRejectionNotFound = errors.New("posting or application was not found")
	ErrFinalistRejectionConflict = errors.New("one or more applications are no longer eligible for finalist rejection")
)

type RejectedFinalist struct {
	ID                  string `json:"id"`
	ReferenceNumber     int    `json:"referenceNumber"`
	PostingID           string `json:"postingId"`
	Status              string `json:"status"`
	IdentityHidden      bool   `json:"identityHidden"`
	FinalDecision       bool   `json:"finalDecision"`
	Closed              bool   `json:"closed"`
	PipelineExecutionID string `json:"pipelineExecutionId"`
}

func (r *OfferRepository) RejectFinalists(ctx context.Context, companyID, postingID string, applicationIDs []string, reason string) ([]RejectedFinalist, error) {
	if len(applicationIDs) == 0 || (postingID == "" && len(applicationIDs) != 1) {
		return nil, ErrFinalistRejectionConflict
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// Lock the posting before the selected applications, as offer creation does.
	if postingID == "" {
		err = tx.QueryRow(ctx, `SELECT j.id FROM job_postings j
			JOIN applications a ON a.posting_id = j.id
			WHERE a.id = $1::text::uuid AND j.company_id = $2::text::uuid AND j.deleted_at IS NULL
			FOR UPDATE OF j`, applicationIDs[0], companyID).Scan(&postingID)
	} else {
		err = tx.QueryRow(ctx, `SELECT id FROM job_postings WHERE id = $1::text::uuid
			AND company_id = $2::text::uuid AND deleted_at IS NULL FOR UPDATE`, postingID, companyID).Scan(&postingID)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrFinalistRejectionNotFound
	}
	if err != nil {
		return nil, err
	}

	rows, err := tx.Query(ctx, `SELECT a.id::text FROM applications a
		JOIN pipeline_executions e ON e.application_id = a.id
		JOIN pipeline_versions v ON v.id = e.pipeline_version_id
		JOIN pipelines p ON p.id = v.pipeline_id AND p.posting_id = a.posting_id
		WHERE a.posting_id = $1::text::uuid AND a.id = ANY($2::text[]::uuid[])
		  AND a.status = 'finalist' AND a.withdrawn_at IS NULL AND e.status = 'completed'
		ORDER BY a.id FOR UPDATE OF a, e`, postingID, applicationIDs)
	if err != nil {
		return nil, err
	}
	locked, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	if len(locked) != len(applicationIDs) {
		return nil, ErrFinalistRejectionConflict
	}

	var incompatibleOffer bool
	err = tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM offers WHERE application_id = ANY($1::text[]::uuid[]) AND status IN ('pending', 'accepted')
	)`, locked).Scan(&incompatibleOffer)
	if err != nil {
		return nil, err
	}
	if incompatibleOffer {
		return nil, ErrFinalistRejectionConflict
	}

	rows, err = tx.Query(ctx, `
		WITH rejected AS (
			UPDATE applications SET status = 'rejected', final_decision = false, updated_at = statement_timestamp()
			WHERE id = ANY($1::text[]::uuid[]) RETURNING id, reference_number, posting_id, cand_id, status, final_decision
		), executions AS (
			UPDATE pipeline_executions e SET status = 'rejected', updated_at = statement_timestamp(),
				finalist_rejection_reason = $2::text, rejection_feedback = jsonb_build_object('status', 'pending'),
				feedback_is_ai_generated = false, feedback_approved_at = NULL, feedback_released_at = NULL
			FROM rejected a WHERE e.application_id = a.id RETURNING e.id, e.application_id
		)
		SELECT a.id AS id, a.reference_number, a.posting_id, a.status,
			NOT EXISTS (SELECT 1 FROM identity_reveal_records reveal JOIN job_postings j ON j.id=a.posting_id
				WHERE reveal.application_id = a.id AND reveal.candidate_id = a.cand_id AND reveal.revealed_by=j.company_id) AS identity_hidden,
			a.final_decision, true AS closed, e.id AS pipeline_execution_id
		FROM rejected a JOIN executions e ON e.application_id = a.id ORDER BY a.id`, locked, reason)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[RejectedFinalist])
	if err != nil {
		return nil, err
	}
	if len(items) != len(locked) {
		return nil, ErrFinalistRejectionConflict
	}
	return items, tx.Commit(ctx)
}
