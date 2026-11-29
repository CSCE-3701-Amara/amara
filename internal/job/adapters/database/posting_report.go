package database

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/CSCE-3701-Amara/amara/internal/job/domain"
)

type PostingReportRepository struct {
	pool *pgxpool.Pool
}

func NewPostingReportRepository(pool *pgxpool.Pool) *PostingReportRepository {
	return &PostingReportRepository{pool: pool}
}

func (r *PostingReportRepository) CountByStatus(ctx context.Context) (map[string]int64, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT COALESCE(status, $1), COUNT(*)
		FROM job_postings
		WHERE deleted_at IS NULL
		GROUP BY 1`, domain.PostingDraft)
	if err != nil {
		return nil, fmt.Errorf("query posting status counts: %w", err)
	}
	defer rows.Close()

	counts := make(map[string]int64)
	for rows.Next() {
		var status string
		var count int64
		if err := rows.Scan(&status, &count); err != nil {
			return nil, fmt.Errorf("scan posting status count: %w", err)
		}
		counts[status] = count
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read posting status counts: %w", err)
	}
	return counts, nil
}
