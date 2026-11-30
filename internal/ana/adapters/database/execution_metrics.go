package database

import (
	"context"

	"github.com/CSCE-3701-Amara/amara/internal/ana/domain"
	"github.com/jackc/pgx/v5"
)

func SaveExecutionMetrics(ctx context.Context, tx pgx.Tx, attemptID string, metrics domain.ExecutionMetrics) error {
	runtime, memory := metrics.Peaks()
	_, err := tx.Exec(ctx, `
		INSERT INTO ana_assessment_execution_metrics (attempt_id, slowest_runtime_ms, peak_memory_bytes, questions)
		VALUES ($1::uuid, $2, $3, $4::jsonb)
		ON CONFLICT (attempt_id) DO UPDATE SET
			slowest_runtime_ms = EXCLUDED.slowest_runtime_ms,
			peak_memory_bytes = EXCLUDED.peak_memory_bytes,
			questions = EXCLUDED.questions
	`, attemptID, runtime, memory, metrics)
	return err
}
