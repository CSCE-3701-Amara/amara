package database

import (
	"context"
	"errors"

	"github.com/CSCE-3701-Amara/amara/internal/ana/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrTelemetryUnavailable = errors.New("IDE telemetry is unavailable for this attempt")

type IDETelemetry struct {
	pool *pgxpool.Pool
}

func NewIDETelemetry(pool *pgxpool.Pool) *IDETelemetry {
	return &IDETelemetry{pool: pool}
}

func (r *IDETelemetry) Consent(ctx context.Context, candidateID, attemptID string) (bool, error) {
	var enabled bool
	err := r.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM ana_ide_telemetry_consent c
			WHERE c.attempt_id = a.id AND c.notice_version = $3
		)
		FROM assessment_attempts a WHERE a.candidate_id = $1::uuid AND a.id = $2::uuid
	`, candidateID, attemptID, domain.TelemetryNoticeVersion).Scan(&enabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrTelemetryUnavailable
	}
	return enabled, err
}

func (r *IDETelemetry) SetConsent(ctx context.Context, candidateID, attemptID string, enabled bool) error {
	if !enabled {
		_, err := r.pool.Exec(ctx, `
			DELETE FROM ana_ide_telemetry_consent c USING assessment_attempts a
			WHERE c.attempt_id = a.id AND a.candidate_id = $1::uuid AND a.id = $2::uuid
		`, candidateID, attemptID)
		return err
	}
	tag, err := r.pool.Exec(ctx, `
		INSERT INTO ana_ide_telemetry_consent (attempt_id, notice_version)
		SELECT a.id, $3 FROM assessment_attempts a
		WHERE a.candidate_id = $1::uuid AND a.id = $2::uuid AND `+activeCodingAttempt+`
		ON CONFLICT (attempt_id) DO UPDATE SET notice_version = EXCLUDED.notice_version,
			opted_in_at = CASE WHEN ana_ide_telemetry_consent.notice_version = EXCLUDED.notice_version
				THEN ana_ide_telemetry_consent.opted_in_at ELSE now() END
	`, candidateID, attemptID, domain.TelemetryNoticeVersion)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrTelemetryUnavailable
	}
	return err
}

const activeCodingAttempt = `
	a.status = 'in_progress' AND a.submitted_at IS NULL
	AND a.company_ban_paused_at IS NULL AND a.deadline > clock_timestamp()
	AND EXISTS (
		SELECT 1 FROM stage_executions se JOIN pipeline_executions pe ON pe.id = se.pipeline_execution_id
		WHERE se.id = a.stage_execution_id AND pe.status = 'active' AND se.status IN ('available', 'in_progress')
	)
	AND EXISTS (
		SELECT 1 FROM jsonb_array_elements(a.selected_content) m
		CROSS JOIN LATERAL jsonb_array_elements(m->'questions') q WHERE q->>'format' = 'code'
	)`

func (r *IDETelemetry) Ingest(ctx context.Context, candidateID, attemptID string, events []domain.IDEEvent) error {
	var allowed bool
	err := r.pool.QueryRow(ctx, `
		WITH allowed AS MATERIALIZED (
			SELECT a.id, a.started_at, c.opted_in_at
			FROM assessment_attempts a JOIN ana_ide_telemetry_consent c ON c.attempt_id = a.id
			WHERE a.candidate_id = $1::uuid AND a.id = $2::uuid AND c.notice_version = $4
				AND `+activeCodingAttempt+`
			FOR UPDATE OF c FOR SHARE OF a
		), inserted AS (
			INSERT INTO ana_ide_telemetry_events (attempt_id, event_id, event_kind, occurred_at, paste_size)
			SELECT a.id, e.id, e.kind, e."occurredAt", e."pasteSize"
			FROM allowed a CROSS JOIN LATERAL jsonb_to_recordset($3::jsonb)
				AS e(id uuid, kind text, "occurredAt" timestamptz, "pasteSize" int)
			WHERE e."occurredAt" BETWEEN greatest(a.started_at, a.opted_in_at) - interval '1 minute'
				AND statement_timestamp() + interval '1 minute'
			ON CONFLICT DO NOTHING
			RETURNING attempt_id, event_kind
		), queued AS (
			UPDATE ana_ide_telemetry_consent c SET integrity_pending = true
			WHERE EXISTS (
				SELECT 1 FROM inserted i WHERE i.attempt_id = c.attempt_id AND i.event_kind <> 'keystroke'
			)
		)
		SELECT EXISTS (SELECT 1 FROM allowed)
	`, candidateID, attemptID, events, domain.TelemetryNoticeVersion).Scan(&allowed)
	if err == nil && !allowed {
		return ErrTelemetryUnavailable
	}
	return err
}

func (r *IDETelemetry) PurgeExpired(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `
		DELETE FROM ana_integrity_reviews WHERE expires_at <= now()
			AND (reviewed_at IS NOT NULL OR score <= 70);
		DELETE FROM ana_ide_telemetry_events WHERE received_at < now() - interval '7 days';
		DELETE FROM ana_ide_telemetry_consent c USING assessment_attempts a
		WHERE c.attempt_id = a.id AND a.deadline < now() - interval '7 days'
			AND NOT c.integrity_pending
			AND NOT EXISTS (
				SELECT 1 FROM ana_integrity_reviews r
				WHERE r.attempt_id = c.attempt_id AND r.score > 70 AND r.reviewed_at IS NULL
			);
	`)
	return err
}
