package database

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
)

type EntityReportRepository struct{ pool *pgxpool.Pool }

func NewEntityReportRepository(pool *pgxpool.Pool) *EntityReportRepository {
	return &EntityReportRepository{pool: pool}
}

const entityReportColumns = `id::text, reporter_account_id::text, reporter_account_type,
	target_account_id::text, target_account_type, reason, evidence_url, status,
	resolution_notes, reviewer_id::text, created_at, updated_at`

func scanEntityReport(row pgx.Row) (domain.EntityReport, error) {
	var report domain.EntityReport
	var evidence, notes, reviewer pgtype.Text
	err := row.Scan(&report.ID, &report.ReporterID, &report.ReporterType, &report.TargetID,
		&report.TargetType, &report.Reason, &evidence, &report.Status, &notes, &reviewer,
		&report.CreatedAt, &report.UpdatedAt)
	if evidence.Valid { report.EvidenceURL = &evidence.String }
	if notes.Valid { report.ResolutionNotes = &notes.String }
	if reviewer.Valid { report.ReviewerID = &reviewer.String }
	return report, err
}

func (r *EntityReportRepository) CreateEntityReport(ctx context.Context, reporterID string, reporterType domain.AccountType, companyID string, input domain.EntityReportCreate) (domain.EntityReport, error) {
	reporterUUID, err := parseUUID(reporterID)
	if err != nil { return domain.EntityReport{}, domain.ErrInvalidEntityReport }
	targetUUID, err := parseUUID(input.TargetID)
	if err != nil { return domain.EntityReport{}, domain.ErrInvalidEntityReport }
	tx, err := r.pool.Begin(ctx)
	if err != nil { return domain.EntityReport{}, err }
	defer tx.Rollback(ctx)

	var label string
	switch {
	case reporterType == domain.AccountTypeCandidate && input.TargetType == domain.ReportCompany:
		err = tx.QueryRow(ctx, `SELECT COALESCE(NULLIF(display_name,''),legal_name)
			FROM companies WHERE id=$1 AND approved AND deleted_at IS NULL AND deactivated_at IS NULL
			AND NOT COALESCE(banned,FALSE)`, targetUUID).Scan(&label)
	case reporterType == domain.AccountTypeCompany && input.TargetType == domain.ReportCandidate:
		companyUUID, parseErr := parseUUID(companyID)
		if parseErr != nil || companyUUID != reporterUUID { return domain.EntityReport{}, domain.ErrInvalidEntityReport }
		err = tx.QueryRow(ctx, `SELECT c.name FROM candidates c WHERE c.id=$1 AND c.deleted_at IS NULL
			AND c.deactivated_at IS NULL AND NOT COALESCE(c.banned,FALSE)
			AND EXISTS (SELECT 1 FROM applications a JOIN job_postings p ON p.id=a.posting_id
				WHERE a.cand_id=c.id AND p.company_id=$2 AND p.deleted_at IS NULL)`, targetUUID, companyUUID).Scan(&label)
	default:
		return domain.EntityReport{}, domain.ErrInvalidEntityReport
	}
	if errors.Is(err, pgx.ErrNoRows) { return domain.EntityReport{}, domain.ErrEntityReportTargetNotFound }
	if err != nil { return domain.EntityReport{}, fmt.Errorf("load report target: %w", err) }

	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM auth_entity_reports WHERE reporter_account_id=$1
		AND reporter_account_type=$2 AND target_account_id=$3 AND target_account_type=$4
		AND status IN ('pending','in_review'))`, reporterUUID, string(reporterType), targetUUID, input.TargetType).Scan(&exists); err != nil {
		return domain.EntityReport{}, err
	}
	if exists { return domain.EntityReport{}, domain.ErrEntityReportExists }
	var report domain.EntityReport
	err = tx.QueryRow(ctx, `INSERT INTO auth_entity_reports
		(reporter_account_id, reporter_account_type, target_account_id, target_account_type, reason, evidence_url)
		VALUES ($1,$2,$3,$4,$5,$6) RETURNING `+entityReportColumns,
		reporterUUID, string(reporterType), targetUUID, input.TargetType, input.Reason, nullIfEmpty(input.EvidenceURL)).
		Scan(&report.ID, &report.ReporterID, &report.ReporterType, &report.TargetID, &report.TargetType,
			&report.Reason, &report.EvidenceURL, &report.Status, &report.ResolutionNotes, &report.ReviewerID,
			&report.CreatedAt, &report.UpdatedAt)
	if err != nil { return domain.EntityReport{}, fmt.Errorf("create entity report: %w", err) }
	if err := tx.Commit(ctx); err != nil { return domain.EntityReport{}, err }
	report.TargetLabel = label
	return report, nil
}

func (r *EntityReportRepository) ListEntityReports(ctx context.Context, status string, limit int32, offset int64) (domain.EntityReportPage, error) {
	page := domain.EntityReportPage{Data: []domain.EntityReport{}, Pagination: domain.CompanyRegistrationPagination{Limit: limit, Offset: offset}}
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM auth_entity_reports WHERE ($1::text='' OR status=$1)`, status).Scan(&page.Pagination.Total); err != nil {
		return domain.EntityReportPage{}, fmt.Errorf("count entity reports: %w", err)
	}
	rows, err := r.pool.Query(ctx, `SELECT `+strings.ReplaceAll(entityReportColumns, "reviewer_id::text", "reviewer_id::text")+`,
		CASE WHEN target_account_type='candidate' THEN (SELECT name FROM candidates WHERE id=target_account_id)
		ELSE (SELECT COALESCE(NULLIF(display_name,''),legal_name) FROM companies WHERE id=target_account_id) END AS target_label
		FROM auth_entity_reports WHERE ($1::text='' OR status=$1)
		ORDER BY created_at DESC,id DESC LIMIT $2 OFFSET $3`, status, limit, offset)
	if err != nil { return domain.EntityReportPage{}, fmt.Errorf("query entity reports: %w", err) }
	defer rows.Close()
	for rows.Next() {
		var report domain.EntityReport
		var evidence, notes, reviewer pgtype.Text
		if err := rows.Scan(&report.ID, &report.ReporterID, &report.ReporterType, &report.TargetID,
			&report.TargetType, &report.Reason, &evidence, &report.Status, &notes, &reviewer,
			&report.CreatedAt, &report.UpdatedAt, &report.TargetLabel); err != nil {
			return domain.EntityReportPage{}, fmt.Errorf("scan entity report: %w", err)
		}
		if evidence.Valid { report.EvidenceURL = &evidence.String }
		if notes.Valid { report.ResolutionNotes = &notes.String }
		if reviewer.Valid { report.ReviewerID = &reviewer.String }
		page.Data = append(page.Data, report)
	}
	if err := rows.Err(); err != nil { return domain.EntityReportPage{}, err }
	return page, nil
}

func (r *EntityReportRepository) ResolveEntityReport(ctx context.Context, id, reviewer string, resolution domain.EntityReportResolution) (domain.EntityReport, error) {
	reportID, err := parseUUID(id)
	if err != nil { return domain.EntityReport{}, domain.ErrEntityReportNotFound }
	reviewerID, err := parseUUID(reviewer)
	if err != nil { return domain.EntityReport{}, domain.ErrInvalidEntityReport }
	tx, err := r.pool.Begin(ctx)
	if err != nil { return domain.EntityReport{}, err }
	defer tx.Rollback(ctx)
	var currentStatus string
	err = tx.QueryRow(ctx, `SELECT status FROM auth_entity_reports WHERE id=$1 FOR UPDATE`, reportID).Scan(&currentStatus)
	if errors.Is(err, pgx.ErrNoRows) { return domain.EntityReport{}, domain.ErrEntityReportNotFound }
	if err != nil { return domain.EntityReport{}, err }
	if currentStatus == domain.ReportResolved || currentStatus == domain.ReportDismissed {
		return EntityReportRepository{}.getReport(ctx, tx, reportID, true)
	}
	if _, err := tx.Exec(ctx, `UPDATE auth_entity_reports SET status=$2, resolution_notes=$3,
		reviewer_id=$4, updated_at=now() WHERE id=$1`, reportID, resolution.Status, nullIfEmpty(strings.TrimSpace(resolution.Notes)), reviewerID); err != nil {
		return domain.EntityReport{}, err
	}
	report, err := EntityReportRepository{}.getReport(ctx, tx, reportID, true)
	if err != nil { return domain.EntityReport{}, err }
	if err := tx.Commit(ctx); err != nil { return domain.EntityReport{}, err }
	return report, nil
}

func (r EntityReportRepository) getReport(ctx context.Context, queryer interface { QueryRow(context.Context, string, ...any) pgx.Row }, id pgtype.UUID, label bool) (domain.EntityReport, error) {
	query := `SELECT `+entityReportColumns
	if label {
		query += `, CASE WHEN target_account_type='candidate' THEN (SELECT name FROM candidates WHERE id=target_account_id)
			ELSE (SELECT COALESCE(NULLIF(display_name,''),legal_name) FROM companies WHERE id=target_account_id) END`
	}
	query += ` FROM auth_entity_reports WHERE id=$1`
	if !label { query += `, CASE WHEN target_account_type='candidate' THEN (SELECT name FROM candidates WHERE id=target_account_id)
		ELSE (SELECT COALESCE(NULLIF(display_name,''),legal_name) FROM companies WHERE id=target_account_id) END` }
	var report domain.EntityReport
	var evidence, notes, reviewer pgtype.Text
	err := queryer.QueryRow(ctx, query, id).Scan(&report.ID, &report.ReporterID, &report.ReporterType, &report.TargetID,
		&report.TargetType, &report.Reason, &evidence, &report.Status, &notes, &reviewer,
		&report.CreatedAt, &report.UpdatedAt, &report.TargetLabel)
	if evidence.Valid { report.EvidenceURL = &evidence.String }
	if notes.Valid { report.ResolutionNotes = &notes.String }
	if reviewer.Valid { report.ReviewerID = &reviewer.String }
	return report, err
}
