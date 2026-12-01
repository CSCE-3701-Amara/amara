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

func (r *PostingReportRepository) Load(ctx context.Context) (domain.AdminReport, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT 'postings' AS category, COALESCE(status, $1) AS status, COUNT(*)
		FROM job_postings
		WHERE deleted_at IS NULL
		GROUP BY 2
		UNION ALL
		SELECT 'applications', COALESCE(status, 'unknown'), COUNT(*)
		FROM applications
		GROUP BY 2
		UNION ALL
		SELECT 'companyRegistrations', status, COUNT(*)
		FROM auth_company_registration_requests
		GROUP BY status
		UNION ALL
		SELECT 'accounts', 'companies', COUNT(*)
		FROM companies
		WHERE deleted_at IS NULL
		UNION ALL
		SELECT 'accounts', 'candidates', COUNT(*)
		FROM candidates
		WHERE deleted_at IS NULL
		UNION ALL
		SELECT 'accounts', 'interviewers', COUNT(*)
		FROM interviewers
		WHERE deleted_at IS NULL`, domain.PostingDraft)
	if err != nil {
		return domain.AdminReport{}, fmt.Errorf("query administrative report: %w", err)
	}
	defer rows.Close()

	report := domain.AdminReport{
		CountsByStatus:                    make(map[string]int64),
		ApplicationCountsByStatus:         make(map[string]int64),
		CompanyRegistrationCountsByStatus: make(map[string]int64),
		AccountCounts:                     make(map[string]int64),
	}
	for rows.Next() {
		var category, status string
		var count int64
		if err := rows.Scan(&category, &status, &count); err != nil {
			return domain.AdminReport{}, fmt.Errorf("scan administrative report: %w", err)
		}
		switch category {
		case "postings":
			report.CountsByStatus[status] = count
		case "applications":
			report.ApplicationCountsByStatus[status] = count
		case "companyRegistrations":
			report.CompanyRegistrationCountsByStatus[status] = count
		case "accounts":
			report.AccountCounts[status] = count
		}
	}
	if err := rows.Err(); err != nil {
		return domain.AdminReport{}, fmt.Errorf("read administrative report: %w", err)
	}
	return report, nil
}
