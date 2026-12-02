package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/job/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ApplicationRepository persists submissions and their initial screening result.
type ApplicationRepository struct{ pool *pgxpool.Pool }

func NewApplicationRepository(pool *pgxpool.Pool) *ApplicationRepository {
	return &ApplicationRepository{pool: pool}
}

// ListForPosting returns screening results for a posting owned by the company.
func (r *ApplicationRepository) ListForPosting(ctx context.Context, companyID, postingID, status string, screenedOut *bool, limit, offset int) (json.RawMessage, error) {
	var page json.RawMessage
	err := r.pool.QueryRow(ctx, `
		WITH owned AS (
			SELECT id FROM job_postings WHERE id = $1::uuid AND company_id = $2::uuid AND deleted_at IS NULL
		), results AS (
			SELECT a.id, a.created_at, jsonb_build_object(
				'application', jsonb_build_object('id', a.id, 'postingId', a.posting_id,
					'referenceNumber', a.reference_number, 'status', COALESCE(a.status, 'submitted'),
					'screenedOut', COALESCE(a.screened_out, false),
					'identityHidden', policy.id IS NULL OR
						(COALESCE(policy.anonymity_enabled, FALSE) AND reveal.id IS NULL)),
				'anonymousIdentifier', COALESCE(pe.anonymous_identifier, md5(a.id::text || ':application')::uuid),
				'screeningSummary', CASE
					WHEN cardinality(a.failed_screening_criteria) > 0 THEN array_to_string(a.failed_screening_criteria, ' ')
					WHEN cardinality(a.failed_amarat) > 0 THEN 'Previous Amarat screening: ' || array_to_string(a.failed_amarat, ', ')
					ELSE NULL END
			) || CASE WHEN policy.id IS NOT NULL
					AND (NOT COALESCE(policy.anonymity_enabled, FALSE) OR reveal.id IS NOT NULL)
					AND c.deleted_at IS NULL
				THEN jsonb_build_object('identity', jsonb_build_object('candidateId', c.id, 'name', c.name))
				ELSE '{}'::jsonb END AS entry
			FROM owned p JOIN applications a ON a.posting_id = p.id
			JOIN candidates c ON c.id = a.cand_id
			LEFT JOIN pipeline_executions pe ON pe.application_id = a.id
			LEFT JOIN pipeline_versions version ON version.id = pe.pipeline_version_id
			LEFT JOIN pipelines policy ON policy.id = version.pipeline_id
			LEFT JOIN identity_reveal_records reveal ON reveal.application_id = a.id
				AND reveal.candidate_id = a.cand_id AND reveal.revealed_by = $2::uuid
			WHERE ($3 = '' OR COALESCE(a.status, 'submitted') = $3)
			  AND ($4::boolean IS NULL OR COALESCE(a.screened_out, false) = $4)
		), page AS (
			SELECT * FROM results ORDER BY created_at DESC NULLS LAST, id DESC LIMIT $5 OFFSET $6
		)
		SELECT jsonb_build_object(
			'data', (SELECT COALESCE(jsonb_agg(entry ORDER BY created_at DESC NULLS LAST, id DESC), '[]') FROM page),
			'pagination', jsonb_build_object('limit', $5::integer, 'offset', $6::bigint, 'total', (SELECT count(*) FROM results))
		) FROM owned`, postingID, companyID, status, screenedOut, limit, offset).Scan(&page)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrPostingNotFound
	}
	return page, err
}

func (r *ApplicationRepository) Apply(ctx context.Context, postingID, candidateID string) (domain.Application, error) {
	if r == nil || r.pool == nil {
		return domain.Application{}, errors.New("application database is not configured")
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Application{}, fmt.Errorf("begin application submission: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Match company ban and publication lock order before locking the posting.
	var employer string
	err = tx.QueryRow(ctx, `SELECT c.id::text FROM companies c
  JOIN job_postings j ON j.company_id = c.id
  WHERE j.id = $1::uuid FOR SHARE OF c`, postingID).Scan(&employer)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Application{}, domain.ErrPostingNotFound
	}
	if err != nil {
		return domain.Application{}, fmt.Errorf("check employer eligibility: %w", err)
	}
	// Serialize per posting so simultaneous requests cannot exceed max_applications.
	var postingStatus string
	var opening, deadline, deletedAt *time.Time
	var maxApplications, minimumExperience *int32
	err = tx.QueryRow(ctx, `SELECT status,application_opening,application_deadline,max_applications,minimum_years_of_experience,deleted_at FROM job_postings WHERE id=$1::uuid AND company_id=$2::uuid FOR UPDATE`, postingID, employer).Scan(&postingStatus, &opening, &deadline, &maxApplications, &minimumExperience, &deletedAt)
	if errors.Is(err, pgx.ErrNoRows) || deletedAt != nil {
		return domain.Application{}, domain.ErrPostingNotFound
	}
	if err != nil {
		return domain.Application{}, fmt.Errorf("load posting: %w", err)
	}
	var now time.Time
	if err := tx.QueryRow(ctx, "SELECT clock_timestamp() AT TIME ZONE 'UTC'").Scan(&now); err != nil {
		return domain.Application{}, fmt.Errorf("read database time: %w", err)
	}
	if postingStatus == domain.PostingArchived {
		if deadline != nil && !now.Before(*deadline) {
			return domain.Application{}, domain.ErrApplicationDeadlinePassed
		}
		return domain.Application{}, domain.ErrApplicationPostingArchived
	}
	if postingStatus != domain.PostingPublished {
		return domain.Application{}, domain.ErrApplicationPostingUnavailable
	}
	if opening != nil && now.Before(*opening) {
		return domain.Application{}, domain.ErrApplicationNotOpenYet
	}
	if deadline != nil && !now.Before(*deadline) {
		return domain.Application{}, domain.ErrApplicationDeadlinePassed
	}
	var employerEligible bool
	if err := tx.QueryRow(ctx, `SELECT deleted_at IS NULL AND deactivated_at IS NULL
		AND NOT COALESCE(banned, FALSE) FROM companies WHERE id = $1::uuid`, employer).Scan(&employerEligible); err != nil {
		return domain.Application{}, fmt.Errorf("check employer eligibility: %w", err)
	}
	if !employerEligible {
		return domain.Application{}, domain.ErrApplicationPostingUnavailable
	}
	var yearsOfExperience *int32
	err = tx.QueryRow(ctx, `SELECT years_of_experience FROM candidates
		WHERE id=$1::uuid AND deleted_at IS NULL AND deactivated_at IS NULL AND NOT COALESCE(banned,FALSE)`, candidateID).Scan(&yearsOfExperience)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Application{}, domain.ErrCandidateUnavailable
	}
	if err != nil {
		return domain.Application{}, fmt.Errorf("load eligible candidate experience: %w", err)
	}
	var duplicate bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM applications WHERE posting_id=$1::uuid AND cand_id=$2::uuid)`, postingID, candidateID).Scan(&duplicate); err != nil {
		return domain.Application{}, fmt.Errorf("check duplicate application: %w", err)
	}
	if duplicate {
		return domain.Application{}, domain.ErrDuplicateApplication
	}
	if maxApplications != nil {
		var count int64
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM applications WHERE posting_id=$1::uuid`, postingID).Scan(&count); err != nil {
			return domain.Application{}, fmt.Errorf("count applications: %w", err)
		}
		if domain.ApplicationCapReached(maxApplications, count) {
			return domain.Application{}, domain.ErrApplicationLimitReached
		}
	}
	failed := domain.FailedExperienceCriteria(minimumExperience, yearsOfExperience)

	appStatus := domain.ApplicationAdmitted
	screenedOut := len(failed) > 0
	if screenedOut {
		appStatus = domain.ApplicationScreenedOut
	}
	result := domain.Application{FailedAmarat: []string{}}
	err = tx.QueryRow(ctx, `INSERT INTO applications(id,posting_id,cand_id,status,created_at,updated_at,submitted_at,screened_out,screening_completed_at,failed_screening_criteria)
 VALUES(gen_random_uuid(),$1::uuid,$2::uuid,$3,clock_timestamp(),clock_timestamp(),clock_timestamp(),$4,clock_timestamp(),$5)
 RETURNING id::text,reference_number,posting_id::text,status,submitted_at,screened_out,screening_completed_at,failed_screening_criteria`,
		postingID, candidateID, appStatus, screenedOut, failed).Scan(&result.ID, &result.ReferenceNumber, &result.PostingID, &result.Status, &result.SubmittedAt, &result.ScreenedOut, &result.ScreeningCompletedAt, &result.FailedScreeningCriteria)
	if err != nil {
		return domain.Application{}, fmt.Errorf("save screened application: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Application{}, fmt.Errorf("commit submission: %w", err)
	}
	// The INVW worker picks up admitted applications after commit.
	return result, nil
}
