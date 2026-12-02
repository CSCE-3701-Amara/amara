package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/CSCE-3701-Amara/amara/internal/cand/domain"
)

type ApplicationTrackingRepository struct {
	pool *pgxpool.Pool
}

func NewApplicationTrackingRepository(pool *pgxpool.Pool) *ApplicationTrackingRepository {
	return &ApplicationTrackingRepository{pool: pool}
}

const trackingColumns = `
	a.id::text AS id, a.reference_number, p.id::text AS posting_id, p.title,
	COALESCE(NULLIF(c.display_name, ''), c.legal_name) AS company_name,
	a.created_at, a.updated_at, a.submitted_at, a.withdrawn_at, a.screened_out, a.screening_completed_at,
	COALESCE(w.anonymity_enabled, FALSE) AND NOT EXISTS (SELECT 1 FROM identity_reveal_records r
		WHERE r.application_id = a.id AND r.candidate_id = a.cand_id AND r.revealed_by = p.company_id) AS identity_hidden,
	CASE
		WHEN a.withdrawn_at IS NOT NULL THEN 'withdrawn'
		WHEN a.screened_out IS TRUE THEN 'screened_out'
		WHEN a.company_ban_suspended_at IS NOT NULL THEN 'suspended'
		WHEN a.status = 'offer_pending' AND EXISTS (
			SELECT 1 FROM offers o WHERE o.application_id = a.id AND o.status = 'pending'
			AND o.response_deadline <= now()
		) THEN 'offer_expired'
		WHEN a.status IN ('offer_pending', 'offer_accepted', 'offer_declined', 'offer_expired') THEN a.status
		WHEN a.final_decision IS FALSE THEN 'rejected'
		WHEN a.final_decision IS TRUE THEN 'completed'
		WHEN a.status = 'finalist' THEN a.status
		WHEN e.status <> 'active' THEN e.status
		WHEN e.status = 'active' THEN 'in_progress'
		ELSE COALESCE(NULLIF(a.status, ''), 'submitted')
	END AS status`

const trackingFrom = `
	FROM applications a
	JOIN job_postings p ON p.id = a.posting_id
	JOIN companies c ON c.id = p.company_id
	LEFT JOIN pipeline_executions e ON e.application_id = a.id
	LEFT JOIN pipeline_versions v ON v.id = e.pipeline_version_id
	LEFT JOIN pipelines w ON w.id = v.pipeline_id
	WHERE a.cand_id = $1::uuid`

func (r *ApplicationTrackingRepository) List(ctx context.Context, candidateID string, filter domain.ApplicationFilter) (domain.ApplicationPage, error) {
	page := domain.ApplicationPage{
		Data:       make([]domain.ApplicationSummary, 0),
		Pagination: domain.ApplicationPagination{Limit: filter.Limit, Offset: filter.Offset},
	}
	// Count and read the page against the same snapshot, including when the offset is past the end.
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return domain.ApplicationPage{}, fmt.Errorf("begin application history read: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const filtered = " FROM (SELECT " + trackingColumns + trackingFrom +
		") AS history WHERE ($2::text = '' OR status = $2)"
	err = tx.QueryRow(ctx, "SELECT count(*)"+filtered, candidateID, filter.Status).Scan(&page.Pagination.Total)
	if err != nil {
		return domain.ApplicationPage{}, fmt.Errorf("count application history: %w", err)
	}

	rows, err := tx.Query(ctx, "SELECT *"+filtered+
		" ORDER BY COALESCE(submitted_at, created_at) DESC NULLS LAST, id DESC LIMIT $3 OFFSET $4",
		candidateID, filter.Status, filter.Limit, filter.Offset)
	if err != nil {
		return domain.ApplicationPage{}, fmt.Errorf("query application history: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var summary domain.ApplicationSummary
		if err := rows.Scan(summaryFields(&summary)...); err != nil {
			return domain.ApplicationPage{}, fmt.Errorf("scan application history: %w", err)
		}
		summary.Closed = applicationClosed(summary.Status)
		page.Data = append(page.Data, summary)
	}
	if err := rows.Err(); err != nil {
		return domain.ApplicationPage{}, fmt.Errorf("read application history: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.ApplicationPage{}, fmt.Errorf("complete application history read: %w", err)
	}
	return page, nil
}

func (r *ApplicationTrackingRepository) Get(ctx context.Context, candidateID, applicationID string) (domain.ApplicationDetail, error) {
	var detail domain.ApplicationDetail
	fields := append(summaryFields(&detail.ApplicationSummary),
		&detail.PipelineExecutionID, &detail.FinalDecision, &detail.FinalFeedback, &detail.RejectionFeedback)
	err := r.pool.QueryRow(ctx, "SELECT "+trackingColumns+`,
		e.id::text, a.final_decision,
		CASE WHEN e.feedback_released_at <= now() THEN a.final_feedback END,
		CASE WHEN e.feedback_released_at <= now() AND e.rejection_feedback IS NOT NULL THEN
			jsonb_build_object('summary', COALESCE(e.rejection_feedback->>'summary', e.rejection_feedback->>'feedback'),
				'aiGenerated', e.feedback_is_ai_generated) END`+
		trackingFrom+" AND a.id = $2::uuid", candidateID, applicationID).Scan(fields...)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ApplicationDetail{}, domain.ErrApplicationNotFound
	}
	if err != nil {
		return domain.ApplicationDetail{}, fmt.Errorf("read application detail: %w", err)
	}

	detail.Closed = applicationClosed(detail.Status)
	if !detail.Closed {
		detail.FinalFeedback = nil
		detail.RejectionFeedback = nil
	}
	return detail, nil
}

func (r *ApplicationTrackingRepository) Withdraw(ctx context.Context, candidateID, applicationID, reason string) (domain.ApplicationDetail, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.ApplicationDetail{}, fmt.Errorf("begin application withdrawal: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var status, pipelineStatus string
	var finalDecision *bool
	var withdrawnAt *time.Time
	var screenedOut *bool
	var acceptedOffer bool
	err = tx.QueryRow(ctx, `SELECT COALESCE(a.status, ''), a.final_decision, a.withdrawn_at, a.screened_out,
		EXISTS (SELECT 1 FROM offers o WHERE o.application_id = a.id AND o.status = 'accepted'),
        coalesce((SELECT pe.status FROM pipeline_executions pe WHERE pe.application_id=a.id),'')
		FROM applications a WHERE a.id = $1::uuid AND a.cand_id = $2::uuid FOR UPDATE OF a`,
		applicationID, candidateID).Scan(&status, &finalDecision, &withdrawnAt, &screenedOut, &acceptedOffer, &pipelineStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ApplicationDetail{}, domain.ErrApplicationNotFound
	}
	if err != nil {
		return domain.ApplicationDetail{}, fmt.Errorf("lock application for withdrawal: %w", err)
	}
	if withdrawnAt != nil || finalDecision != nil || acceptedOffer || (screenedOut != nil && *screenedOut) ||
		pipelineStatus == "rejected" || pipelineStatus == "withdrawn" || pipelineStatus == "cancelled" ||
		status == "screened_out" || status == "completed" || status == "rejected" ||
		status == "cancelled" || status == "closed" || status == "offer_accepted" ||
		status == "offer_declined" || status == "offer_expired" {
		return domain.ApplicationDetail{}, domain.ErrApplicationWithdrawalConflict
	}

	var now time.Time
	if err := tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
		return domain.ApplicationDetail{}, fmt.Errorf("read withdrawal time: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE applications
		SET status = 'withdrawn', withdrawn_at = $3, withdrawal_reason = $4, updated_at = $3
		WHERE id = $1::uuid AND cand_id = $2::uuid`, applicationID, candidateID, now, reason); err != nil {
		return domain.ApplicationDetail{}, fmt.Errorf("mark application withdrawn: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE offers SET status = 'withdrawn', withdrawn_at = $2, updated_at = $2
		WHERE application_id = $1::uuid AND status = 'pending'`, applicationID, now); err != nil {
		return domain.ApplicationDetail{}, fmt.Errorf("withdraw pending application offers: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE notifications SET voided_at = statement_timestamp()
		WHERE resource_id IN (SELECT id FROM offers WHERE application_id = $1::uuid)
			AND event_type = 'offer.response_reminder' AND voided_at IS NULL AND email_status <> 'sending'`,
		applicationID); err != nil {
		return domain.ApplicationDetail{}, fmt.Errorf("void pending offer reminders: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE stage_executions se SET status = 'cancelled',
		completed_at = COALESCE(se.completed_at, $2)
		FROM pipeline_executions pe
		WHERE pe.application_id = $1::uuid AND pe.id = se.pipeline_execution_id
			AND pe.status IN ('active','suspended')
			AND se.status IN ('locked', 'available', 'in_progress', 'pending_grading', 'held')`,
		applicationID, now); err != nil {
		return domain.ApplicationDetail{}, fmt.Errorf("cancel application stages: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE pipeline_executions SET status = 'withdrawn',
		completed_at = COALESCE(completed_at, $2), updated_at = $2
		WHERE application_id = $1::uuid AND status IN ('active','suspended')`, applicationID, now); err != nil {
		return domain.ApplicationDetail{}, fmt.Errorf("cancel application pipeline: %w", err)
	}

	var detail domain.ApplicationDetail
	fields := append(summaryFields(&detail.ApplicationSummary),
		&detail.PipelineExecutionID, &detail.FinalDecision, &detail.FinalFeedback, &detail.RejectionFeedback)
	err = tx.QueryRow(ctx, "SELECT "+trackingColumns+`,
		e.id::text, a.final_decision,
		CASE WHEN e.feedback_released_at <= now() THEN a.final_feedback END,
		CASE WHEN e.feedback_released_at <= now() AND e.rejection_feedback IS NOT NULL THEN
			jsonb_build_object('summary', COALESCE(e.rejection_feedback->>'summary', e.rejection_feedback->>'feedback'),
				'aiGenerated', e.feedback_is_ai_generated) END`+
		trackingFrom+" AND a.id = $2::uuid", candidateID, applicationID).Scan(fields...)
	if err != nil {
		return domain.ApplicationDetail{}, fmt.Errorf("read withdrawn application: %w", err)
	}
	detail.Closed = applicationClosed(detail.Status)
	if !detail.Closed {
		detail.FinalFeedback = nil
		detail.RejectionFeedback = nil
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.ApplicationDetail{}, fmt.Errorf("commit application withdrawal: %w", err)
	}
	return detail, nil
}

func summaryFields(summary *domain.ApplicationSummary) []any {
	return []any{&summary.ID, &summary.ReferenceNumber, &summary.PostingID, &summary.JobTitle,
		&summary.CompanyName, &summary.CreatedAt, &summary.UpdatedAt, &summary.SubmittedAt,
		&summary.WithdrawnAt, &summary.ScreenedOut, &summary.ScreeningCompletedAt, &summary.IdentityHidden, &summary.Status}
}

func applicationClosed(status string) bool {
	switch status {
	case "screened_out", "completed", "rejected", "withdrawn", "cancelled", "closed",
		"offer_accepted", "offer_declined", "offer_expired":
		return true
	default:
		return false
	}
}
