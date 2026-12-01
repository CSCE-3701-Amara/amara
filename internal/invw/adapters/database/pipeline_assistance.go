package database

import (
	"context"

	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
)

type PipelineListingContext struct {
	Title          string
	Description    string
	SeniorityLevel string
}

func (r *PipelineRepository) ListingContext(ctx context.Context, company, posting string) (PipelineListingContext, error) {
	var result PipelineListingContext
	err := r.pool.QueryRow(ctx, `
		SELECT title, coalesce(description,''), coalesce(seniority_level,'')
		FROM job_postings
		WHERE id=$1::uuid AND company_id=$2::uuid AND deleted_at IS NULL`, posting, company).
		Scan(&result.Title, &result.Description, &result.SeniorityLevel)
	if err != nil {
		return PipelineListingContext{}, pipelineError(err)
	}
	return result, nil
}

func (r *PipelineRepository) ValidateDraftInterviewers(ctx context.Context, company string, interviewerIDs []string) error {
	if len(interviewerIDs) == 0 {
		return nil
	}
	var count int
	err := r.pool.QueryRow(ctx, `
		SELECT count(*) FROM interviewers
		WHERE company_id=$1::uuid AND id::text=ANY($2::text[])
			AND account_status='active' AND deleted_at IS NULL AND deactivated_at IS NULL`, company, interviewerIDs).Scan(&count)
	if err != nil {
		return err
	}
	if count != len(interviewerIDs) {
		return &domain.InvalidPipelineError{Reason: "Choose active interviewers from your company before generating a live interview stage."}
	}
	return nil
}
