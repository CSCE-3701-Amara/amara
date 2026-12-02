package database

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/CSCE-3701-Amara/amara/internal/cand/domain"
)

type AssessmentResultRepository struct {
	pool *pgxpool.Pool
}

func NewAssessmentResultRepository(pool *pgxpool.Pool) *AssessmentResultRepository {
	return &AssessmentResultRepository{pool: pool}
}

func (r *AssessmentResultRepository) ListByCandidateApplication(ctx context.Context, candidateID, applicationID string) ([]domain.AssessmentResult, bool, error) {
	if r == nil || r.pool == nil {
		return nil, false, fmt.Errorf("candidate assessment result database is not configured")
	}
	rows, err := r.pool.Query(ctx, `
		WITH owned_application AS (
			SELECT id FROM applications WHERE id = $1 AND cand_id = $2
		), results AS (
			SELECT i.id AS assessment_id,
			       CASE WHEN t.evaluated_at IS NOT NULL OR ar.id IS NOT NULL THEN 'evaluated' ELSE 'pending' END AS status,
			       CASE WHEN visibility.result THEN ar.score END AS score,
			       CASE WHEN visibility.result THEN ar.passed END AS passed,
			       CASE WHEN visibility.result THEN coalesce(ar.scored_at, t.evaluated_at) END AS evaluated_at,
			       CASE WHEN visibility.result AND ar.feedback_approved_at <= now()
			            THEN NULLIF(BTRIM(ar.feedback), '') END AS feedback,
			       CASE WHEN visibility.result AND ar.feedback_approved_at <= now()
			            THEN ar.feedback_is_ai_generated END AS ai_generated,
			       NULL::jsonb AS strengths, NULL::jsonb AS improvements,
			       coalesce(visibility.result, false) AS released,
			       coalesce(t.submitted_at, i.deadline) AS position
			FROM owned_application a
			JOIN assessment_instances i ON i.application_id = a.id
			LEFT JOIN assessment_attempts t ON t.instance_id = i.id
			LEFT JOIN assessment_results ar ON ar.instance_id = i.id
			CROSS JOIN LATERAL (
				SELECT coalesce(ar.disclosed_at <= now(), ar.is_disclosed) AS result
			) visibility
			WHERE t.submitted_at IS NOT NULL OR ar.id IS NOT NULL

			UNION ALL

			SELECT legacy.assessment_id, legacy.evaluation_status, NULL::integer,
			       CASE WHEN visibility.result THEN legacy.passed END,
			       CASE WHEN visibility.result THEN legacy.evaluated_at AT TIME ZONE 'UTC' END,
			       CASE WHEN visibility.feedback THEN NULLIF(BTRIM(legacy.feedback_text), '') END,
			       CASE WHEN visibility.feedback THEN legacy.feedback_is_ai_generated END,
			       CASE WHEN visibility.feedback THEN legacy.feedback_strengths END,
			       CASE WHEN visibility.feedback THEN legacy.areas_for_improvement END,
			       coalesce(visibility.result, false),
			       legacy.created_at AT TIME ZONE 'UTC'
			FROM owned_application a
			JOIN application_assessments legacy ON legacy.application_id = a.id
			CROSS JOIN LATERAL (
				SELECT legacy.result_disclosed_at <= (now() AT TIME ZONE 'UTC') AS result,
				       legacy.feedback_disclosed_at <= (now() AT TIME ZONE 'UTC') AS feedback
			) visibility
			WHERE legacy.status IN ('submitted', 'completed')
			AND NOT EXISTS (SELECT 1 FROM assessment_instances i
			                WHERE i.id = legacy.assessment_id AND i.application_id = a.id)
		)
		SELECT assessment_id::text, status, score, passed, evaluated_at, feedback, ai_generated, strengths, improvements, released
		FROM results ORDER BY position, assessment_id`, applicationID, candidateID)
	if err != nil {
		return nil, false, fmt.Errorf("query candidate assessment results: %w", err)
	}
	defer rows.Close()

	results := make([]domain.AssessmentResult, 0)
	applicationFound := false
	for rows.Next() {
		applicationFound = true
		var result domain.AssessmentResult
		var score *int32
		var passed *bool
		var evaluatedAt *time.Time
		var released bool
		var feedbackText *string
		var aiGenerated *bool
		var strengths, improvements []string
		if err := rows.Scan(
			&result.AssessmentID, &result.Status, &score, &passed, &evaluatedAt,
			&feedbackText, &aiGenerated, &strengths, &improvements, &released,
		); err != nil {
			return nil, false, fmt.Errorf("scan candidate assessment result: %w", err)
		}
		result.Score = score
		result.Released = released
		if passed != nil {
			result.Outcome = &domain.AssessmentOutcome{Passed: *passed}
		}
		result.EvaluatedAt = evaluatedAt
		if feedbackText != nil || len(strengths) > 0 || len(improvements) > 0 {
			feedback := &domain.AssessmentFeedback{
				Text: feedbackText, Strengths: strengths, AreasForImprovement: improvements,
			}
			if aiGenerated != nil {
				feedback.AIGenerated = *aiGenerated
			}
			result.Feedback = feedback
		}
		results = append(results, result)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("read candidate assessment results: %w", err)
	}
	if applicationFound {
		return results, true, nil
	}
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM applications WHERE id = $1 AND cand_id = $2)`, applicationID, candidateID).Scan(&applicationFound); err != nil {
		return nil, false, fmt.Errorf("check candidate application ownership: %w", err)
	}
	return results, applicationFound, nil
}
