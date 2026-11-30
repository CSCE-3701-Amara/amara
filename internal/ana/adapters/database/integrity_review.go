package database

import (
	"context"
	"errors"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/ana/domain"
	"github.com/jackc/pgx/v5"
)

type IntegrityReview struct {
	AttemptID  string                     `json:"attemptId"`
	Score      int                        `json:"score"`
	Evidence   []domain.IntegrityEvidence `json:"evidence"`
	ReviewedAt *time.Time                 `json:"reviewedAt"`
}

func (r *IDETelemetry) EvaluatePendingIntegrity(ctx context.Context, limit int) error {
	for range limit {
		evaluated, err := r.evaluateNextIntegrity(ctx)
		if err != nil || !evaluated {
			return err
		}
	}
	return nil
}

func (r *IDETelemetry) evaluateNextIntegrity(ctx context.Context) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	var attempt string
	var optedInAt time.Time
	err = tx.QueryRow(ctx, `
		SELECT attempt_id::text, opted_in_at FROM ana_ide_telemetry_consent
		WHERE integrity_pending AND notice_version = $1 ORDER BY attempt_id LIMIT 1 FOR UPDATE SKIP LOCKED
	`, domain.TelemetryNoticeVersion).Scan(&attempt, &optedInAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	rows, err := tx.Query(ctx, `
		SELECT event_kind, occurred_at, paste_size
		FROM ana_ide_telemetry_events
		WHERE `+eligibleIntegrityEvidence+`
		ORDER BY occurred_at, event_id
	`, attempt, optedInAt)
	if err != nil {
		return false, err
	}
	events, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.IDEEvent, error) {
		var event domain.IDEEvent
		err := row.Scan(&event.Kind, &event.OccurredAt, &event.PasteSize)
		return event, err
	})
	if err != nil {
		return false, err
	}
	risk := domain.EvaluateIntegrity(events)
	_, err = tx.Exec(ctx, `
		INSERT INTO ana_integrity_reviews (attempt_id, score, evidence, expires_at)
		SELECT $1::uuid, $3, $4::jsonb, coalesce(min(received_at), now()) + interval '7 days'
		FROM ana_ide_telemetry_events WHERE `+eligibleIntegrityEvidence+`
		ON CONFLICT (attempt_id) DO UPDATE SET score = EXCLUDED.score, evidence = EXCLUDED.evidence,
			expires_at = EXCLUDED.expires_at,
			reviewed_at = CASE WHEN ana_integrity_reviews.score = EXCLUDED.score
				AND ana_integrity_reviews.evidence = EXCLUDED.evidence
				THEN ana_integrity_reviews.reviewed_at END
	`, attempt, optedInAt, risk.Score, risk.Evidence)
	if err != nil {
		return false, err
	}
	if _, err = tx.Exec(ctx, `UPDATE ana_ide_telemetry_consent SET integrity_pending = false WHERE attempt_id = $1::uuid`, attempt); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

const eligibleIntegrityEvidence = `attempt_id = $1::uuid
	AND event_kind IN ('paste', 'focus_loss', 'focus_return')
	AND received_at >= greatest(now() - interval '7 days', $2)`

const integrityReviewScope = `
	FROM ana_ide_telemetry_consent c
	JOIN assessment_attempts a ON a.id = c.attempt_id
	JOIN stage_executions se ON se.id = a.stage_execution_id
	JOIN pipeline_executions pe ON pe.id = se.pipeline_execution_id
	JOIN applications app ON app.id = pe.application_id
	JOIN job_postings j ON j.id = app.posting_id
	WHERE j.company_id = $1::uuid AND j.deleted_at IS NULL AND a.submitted_at IS NOT NULL
		AND NOT c.integrity_pending AND r.attempt_id = a.id AND r.score > $2 AND r.expires_at > now()
`

func (r *IDETelemetry) ListIntegrityReviews(ctx context.Context, companyID string) ([]IntegrityReview, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT r.attempt_id::text, r.score, r.evidence, r.reviewed_at
		FROM ana_integrity_reviews r
		JOIN LATERAL (SELECT a.submitted_at `+integrityReviewScope+`) scoped ON true
		ORDER BY (r.reviewed_at IS NOT NULL), scoped.submitted_at DESC, r.attempt_id
		LIMIT 100
	`, companyID, domain.IntegrityReviewThreshold)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (IntegrityReview, error) {
		var result IntegrityReview
		err := row.Scan(&result.AttemptID, &result.Score, &result.Evidence, &result.ReviewedAt)
		return result, err
	})
}

func (r *IDETelemetry) MarkIntegrityReviewed(ctx context.Context, companyID, attemptID string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE ana_integrity_reviews r SET reviewed_at = coalesce(r.reviewed_at, now())
		WHERE r.attempt_id = $3::uuid AND EXISTS (SELECT 1 `+integrityReviewScope+`)
	`, companyID, domain.IntegrityReviewThreshold, attemptID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrTelemetryUnavailable
	}
	return err
}
