package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/CSCE-3701-Amara/amara/internal/cand/ports"
)

type JobInterestRepository struct {
	pool *pgxpool.Pool
}

func NewJobInterestRepository(pool *pgxpool.Pool) *JobInterestRepository {
	return &JobInterestRepository{pool: pool}
}

func (r *JobInterestRepository) ListIDs(ctx context.Context, candidateID string) (ports.JobInterestIDs, error) {
	var ids ports.JobInterestIDs
	err := r.pool.QueryRow(ctx, `
		SELECT ARRAY(SELECT posting_id::text FROM candidate_saved_postings WHERE candidate_id = $1 ORDER BY posting_id),
		       ARRAY(SELECT company_id::text FROM candidate_company_follows WHERE candidate_id = $1 ORDER BY company_id),
		       (SELECT COALESCE(jsonb_agg(jsonb_build_object('id', c.id, 'name', `+feedCompanyName+`)
		                        ORDER BY `+feedCompanyName+`, c.id), '[]'::jsonb)
		        FROM candidate_company_follows f JOIN companies c ON c.id = f.company_id
		        WHERE f.candidate_id = $1 AND `+activeCompany+`)`,
		candidateID,
	).Scan(&ids.SavedPostingIDs, &ids.FollowedCompanyIDs, &ids.FollowedCompanies)
	return ids, err
}

func (r *JobInterestRepository) SavePosting(ctx context.Context, candidateID, postingID string) (bool, error) {
	var found bool
	err := r.pool.QueryRow(ctx, `
		WITH target AS (
			SELECT id FROM job_postings WHERE id = $2 AND `+visiblePosting+`
		), saving AS (
			INSERT INTO candidate_saved_postings (candidate_id, posting_id)
			SELECT $1::uuid, id FROM target
			ON CONFLICT (candidate_id, posting_id) DO NOTHING
		)
		SELECT EXISTS (SELECT 1 FROM target)`, candidateID, postingID).Scan(&found)
	return found, err
}

func (r *JobInterestRepository) UnsavePosting(ctx context.Context, candidateID, postingID string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM candidate_saved_postings WHERE candidate_id = $1 AND posting_id = $2`,
		candidateID, postingID)
	return err
}

func (r *JobInterestRepository) FollowCompany(ctx context.Context, candidateID, companyID string) (bool, error) {
	var found bool
	err := r.pool.QueryRow(ctx, `
		WITH target AS (
			SELECT c.id FROM companies c WHERE c.id = $2 AND `+activeCompany+`
		), following AS (
			INSERT INTO candidate_company_follows (candidate_id, company_id)
			SELECT $1::uuid, id FROM target
			ON CONFLICT (candidate_id, company_id) DO NOTHING
		)
		SELECT EXISTS (SELECT 1 FROM target)`, candidateID, companyID).Scan(&found)
	return found, err
}

func (r *JobInterestRepository) UnfollowCompany(ctx context.Context, candidateID, companyID string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM candidate_company_follows WHERE candidate_id = $1 AND company_id = $2`,
		candidateID, companyID)
	return err
}
