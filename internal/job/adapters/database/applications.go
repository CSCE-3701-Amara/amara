package database

import (
	"context"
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
	if err := tx.QueryRow(ctx, "SELECT clock_timestamp()::timestamp").Scan(&now); err != nil {
		return domain.Application{}, fmt.Errorf("read database time: %w", err)
	}
	if !domain.ApplicationIsOpen(postingStatus, opening, deadline, now) {
		return domain.Application{}, domain.ErrApplicationPostingUnavailable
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
