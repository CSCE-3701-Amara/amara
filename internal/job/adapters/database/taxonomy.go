package database

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/CSCE-3701-Amara/amara/internal/job/domain"
)

type TaxonomyRepository struct {
	pool *pgxpool.Pool
}

func NewTaxonomyRepository(pool *pgxpool.Pool) *TaxonomyRepository {
	return &TaxonomyRepository{pool: pool}
}

const taxonomyValueColumns = "id::text, code, label, retired_at"

func scanTaxonomyValue(row pgx.Row) (domain.TaxonomyValue, error) {
	var value domain.TaxonomyValue
	err := row.Scan(&value.ID, &value.Code, &value.Label, &value.RetiredAt)
	return value, err
}

func (r *TaxonomyRepository) List(ctx context.Context, kind domain.TaxonomyKind, includeRetired bool) ([]domain.TaxonomyValue, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT `+taxonomyValueColumns+`
		FROM job_posting_taxonomy_values
		WHERE kind = $1 AND ($2 OR retired_at IS NULL)
		ORDER BY label, code`, kind, includeRetired)
	if err != nil {
		return nil, fmt.Errorf("query taxonomy values: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.TaxonomyValue, error) {
		return scanTaxonomyValue(row)
	})
}

func (r *TaxonomyRepository) Create(ctx context.Context, kind domain.TaxonomyKind, code, label string) (domain.TaxonomyValue, error) {
	value, err := scanTaxonomyValue(r.pool.QueryRow(ctx, `
		INSERT INTO job_posting_taxonomy_values (kind, code, label)
		VALUES ($1, lower($2), $3)
		ON CONFLICT (kind, code) DO NOTHING
		RETURNING `+taxonomyValueColumns, kind, code, label))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.TaxonomyValue{}, domain.ErrTaxonomyCodeInUse
	}
	return value, err
}

func (r *TaxonomyRepository) Rename(ctx context.Context, kind domain.TaxonomyKind, id, label string) (domain.TaxonomyValue, error) {
	value, err := scanTaxonomyValue(r.pool.QueryRow(ctx, `
		UPDATE job_posting_taxonomy_values SET label = $3
		WHERE kind = $1 AND id = $2::uuid
		RETURNING `+taxonomyValueColumns, kind, id, label))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.TaxonomyValue{}, domain.ErrTaxonomyValueNotFound
	}
	return value, err
}

func (r *TaxonomyRepository) Retire(ctx context.Context, kind domain.TaxonomyKind, id string) error {
	result, err := r.pool.Exec(ctx, `
		UPDATE job_posting_taxonomy_values SET retired_at = COALESCE(retired_at, now())
		WHERE kind = $1 AND id = $2::uuid`, kind, id)
	if err != nil {
		return fmt.Errorf("retire taxonomy value: %w", err)
	}
	if result.RowsAffected() == 0 {
		return domain.ErrTaxonomyValueNotFound
	}
	return nil
}

func applyPostingTaxonomies(ctx context.Context, tx pgx.Tx, posting *domain.Posting, previous domain.Posting) error {
	grade, err := resolvePostingTaxonomy(ctx, tx, domain.JobGrades, "seniority_level", posting.SeniorityLevel, previous.SeniorityLevel)
	if err != nil {
		return err
	}
	jobType, err := resolvePostingTaxonomy(ctx, tx, domain.JobTypes, "employment_type", posting.EmploymentType, previous.EmploymentType)
	if err != nil {
		return err
	}
	posting.SeniorityLevel = grade
	posting.EmploymentType = jobType
	return nil
}

// Locks each newly selected value until the posting write commits so
// retirement and assignment cannot race. An unchanged stored value is kept
// byte-for-byte, including historical spelling or a now-retired code.
func resolvePostingTaxonomy(ctx context.Context, tx pgx.Tx, kind domain.TaxonomyKind, field, selected, previous string) (string, error) {
	if previous != "" && strings.EqualFold(strings.TrimSpace(previous), selected) {
		return previous, nil
	}
	var code string
	err := tx.QueryRow(ctx, `
		SELECT code FROM job_posting_taxonomy_values
		WHERE kind = $1 AND code = lower($2) AND retired_at IS NULL
		FOR SHARE`, kind, selected).Scan(&code)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("%w: %s must use an active catalog value", domain.ErrInvalidPosting, field)
	}
	if err != nil {
		return "", fmt.Errorf("resolve posting taxonomy %s: %w", field, err)
	}
	return code, nil
}
