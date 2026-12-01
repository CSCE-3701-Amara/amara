package database

import (
	"context"
	"errors"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/ana/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type EvaluationReportRepository struct {
	pool *pgxpool.Pool
}

func NewEvaluationReportRepository(pool *pgxpool.Pool) *EvaluationReportRepository {
	return &EvaluationReportRepository{pool: pool}
}

const reportOwner = `
	FROM applications app
	JOIN job_postings j ON j.id = app.posting_id
	JOIN candidates c ON c.id = app.cand_id
	WHERE j.company_id = $1::uuid AND app.id = $2::uuid
		AND j.deleted_at IS NULL AND c.deleted_at IS NULL
`

func (r *EvaluationReportRepository) Load(ctx context.Context, companyID, applicationID string) (domain.EvaluationReport, error) {
	report := domain.EvaluationReport{ApplicationID: applicationID}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return report, err
	}
	defer tx.Rollback(ctx)

	var executionID string
	err = tx.QueryRow(ctx, `
		SELECT pe.id::text, CASE WHEN reveal.id IS NULL THEN pe.anonymous_identifier ELSE c.id END::text,
			reveal.id IS NOT NULL
		FROM applications app
		JOIN job_postings j ON j.id = app.posting_id
		JOIN candidates c ON c.id = app.cand_id
		JOIN pipeline_executions pe ON pe.application_id = app.id
		LEFT JOIN identity_reveal_records reveal ON reveal.application_id = app.id AND reveal.candidate_id = c.id
			AND reveal.revealed_by = j.company_id
		WHERE j.company_id = $1::uuid AND app.id = $2::uuid AND j.deleted_at IS NULL AND c.deleted_at IS NULL
	`, companyID, applicationID).Scan(&executionID, &report.CandidateReference, &report.IdentityRevealed)
	if errors.Is(err, pgx.ErrNoRows) {
		return report, domain.ErrReportNotFound
	}
	if err != nil {
		return report, err
	}

	// The integrity migrations are delivered on a separate release branch.
	var integrityAvailable bool
	err = tx.QueryRow(ctx, `SELECT to_regclass('ana_integrity_reviews') IS NOT NULL`).Scan(&integrityAvailable)
	if err != nil {
		return report, err
	}
	if !integrityAvailable {
		return report, domain.ErrReportMetricsPending
	}

	rows, err := tx.Query(ctx, `
		SELECT a.id::text, a.submitted_at, s.passed_cases, s.total_cases, s.pass_rate_score,
			m.slowest_runtime_ms, m.peak_memory_bytes, m.questions,
			coalesce(c.integrity_pending, false),
			risk.score, (risk.score > 70 AND risk.reviewed_at IS NULL) IS TRUE
		FROM stage_executions se
		JOIN assessment_attempts a ON a.stage_execution_id = se.id
		LEFT JOIN ana_technical_scorecards s ON s.attempt_id = a.id
		LEFT JOIN ana_assessment_execution_metrics m ON m.attempt_id = a.id
		LEFT JOIN ana_ide_telemetry_consent c ON c.attempt_id = a.id
		LEFT JOIN ana_integrity_reviews risk ON risk.attempt_id = a.id
		WHERE se.pipeline_execution_id = $1::uuid AND a.submitted_at IS NOT NULL
		AND EXISTS (
			SELECT 1 FROM jsonb_array_elements(a.selected_content) content
			CROSS JOIN LATERAL jsonb_array_elements(content->'questions') question
			WHERE question->>'format' = 'code'
		)
		ORDER BY a.submitted_at, a.id
	`, executionID)
	if err != nil {
		return report, err
	}
	defer rows.Close()
	for rows.Next() {
		var attempt domain.ReportAttempt
		var passed, total, score *int
		var integrityPending, reviewRequired bool
		if err := rows.Scan(&attempt.ID, &attempt.SubmittedAt, &passed, &total, &score,
			&attempt.SlowestRuntimeMs, &attempt.PeakMemoryBytes, &attempt.Questions,
			&integrityPending, &attempt.IntegrityScore, &reviewRequired); err != nil {
			return report, err
		}
		if integrityPending || score == nil || passed == nil || total == nil || attempt.Questions == nil {
			return report, domain.ErrReportMetricsPending
		}
		if reviewRequired {
			return report, domain.ErrReportIntegrityReview
		}
		attempt.PassedCases, attempt.TotalCases, attempt.PassRateScore = *passed, *total, *score
		report.Attempts = append(report.Attempts, attempt)
	}
	if err := rows.Err(); err != nil {
		return report, err
	}
	if len(report.Attempts) == 0 {
		return report, domain.ErrReportMetricsPending
	}
	return report, tx.Commit(ctx)
}

func (r *EvaluationReportRepository) QueueFailure(ctx context.Context, companyID, applicationID string) error {
	tag, err := r.pool.Exec(ctx, `
		INSERT INTO ana_evaluation_report_notifications (application_id, failed_at)
		SELECT app.id, now() `+reportOwner+`
		ON CONFLICT (application_id) DO UPDATE SET failed_at = EXCLUDED.failed_at
	`, companyID, applicationID)
	if err == nil && tag.RowsAffected() == 0 {
		return domain.ErrReportNotFound
	}
	return err
}

func (r *EvaluationReportRepository) ClearFailure(ctx context.Context, companyID, applicationID string) error {
	_, err := r.pool.Exec(ctx, `
		DELETE FROM ana_evaluation_report_notifications n
		WHERE n.application_id = $2::uuid AND EXISTS (SELECT 1 `+reportOwner+`)
	`, companyID, applicationID)
	return err
}

func (r *EvaluationReportRepository) FailureAt(ctx context.Context, companyID, applicationID string) (*time.Time, error) {
	var failure *time.Time
	err := r.pool.QueryRow(ctx, `
		SELECT (SELECT n.failed_at FROM ana_evaluation_report_notifications n WHERE n.application_id = app.id)
	`+reportOwner, companyID, applicationID).Scan(&failure)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrReportNotFound
	}
	return failure, err
}
