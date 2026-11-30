package database

import (
	"context"

	"github.com/CSCE-3701-Amara/amara/internal/ana/domain"
	"github.com/jackc/pgx/v5"
)

// SaveTechnicalScorecard shares the grading transaction so the two records commit together.
func SaveTechnicalScorecard(ctx context.Context, tx pgx.Tx, attemptID string, scorecard domain.TechnicalScorecard) error {
	failures := scorecard.RuntimeFailures
	if failures == nil {
		failures = []domain.RuntimeFailure{}
	}
	_, err := tx.Exec(ctx, `
        INSERT INTO ana_technical_scorecards (attempt_id, passed_cases, total_cases, pass_rate_score, runtime_failures)
        VALUES ($1::uuid, $2, $3, $4, $5::jsonb)
        ON CONFLICT (attempt_id) DO UPDATE SET
            passed_cases = EXCLUDED.passed_cases,
            total_cases = EXCLUDED.total_cases,
            pass_rate_score = EXCLUDED.pass_rate_score,
            runtime_failures = EXCLUDED.runtime_failures
    `, attemptID, scorecard.PassedCases, scorecard.TotalCases, scorecard.PassRate(), failures)
	return err
}
