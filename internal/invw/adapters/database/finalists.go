package database

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
)

func (r *OfferRepository) ListFinalists(ctx context.Context, companyID, postingID string, limit, offset int, rejected bool) (json.RawMessage, error) {
	var page json.RawMessage
	err := r.pool.QueryRow(ctx, `
		WITH posting AS (
			SELECT id FROM job_postings
			WHERE id = $1::text::uuid AND company_id = $2::text::uuid AND deleted_at IS NULL
		), finalists AS (
			SELECT a.id, stages.mean_score,
			       jsonb_build_object(
					'applicationId', a.id,
					'anonymousIdentifier', coalesce(pe.anonymous_identifier, md5(a.id::text || ':finalist')::uuid),
					'stages', stages.items, 'meanScore', stages.mean_score, 'insightsAreSystemGenerated', false,
					'rejectionExecutionId', CASE WHEN $5::boolean THEN pe.id END
			       ) || CASE WHEN revealed.id IS NOT NULL AND c.deleted_at IS NULL
					THEN jsonb_build_object('identity', jsonb_build_object('candidateId', c.id, 'name', c.name))
					ELSE '{}'::jsonb END AS card
			FROM posting p JOIN applications a ON a.posting_id = p.id
			JOIN candidates c ON c.id = a.cand_id
			LEFT JOIN pipeline_executions pe ON pe.application_id = a.id
			LEFT JOIN identity_reveal_records revealed ON revealed.application_id = a.id AND revealed.candidate_id = a.cand_id
			CROSS JOIN LATERAL (
				SELECT avg(coalesce(attempt.final_score, se.score, i.score)) AS mean_score,
				       coalesce(jsonb_agg(
						jsonb_build_object('stageId', ps.id, 'stageName', ps.name, 'status', se.status,
							'score', coalesce(attempt.final_score, se.score, i.score))
						ORDER BY ps.stage_order, ps.id), '[]') AS items
				FROM stage_executions se JOIN pipeline_stages ps ON ps.id = se.stage_id
				LEFT JOIN assessment_attempts attempt ON attempt.stage_execution_id = se.id AND attempt.status = 'scored'
				LEFT JOIN interviews i ON i.stage_execution_id = se.id AND i.status = 'completed'
				WHERE se.pipeline_execution_id = pe.id AND se.status = 'passed'
			) stages
			WHERE (NOT $5::boolean AND a.status = 'finalist') OR
			      ($5::boolean AND a.status = 'rejected' AND pe.finalist_rejection_reason IS NOT NULL)
		)
		SELECT jsonb_build_object(
			'data', (SELECT coalesce(jsonb_agg(card ORDER BY mean_score DESC NULLS LAST, id), '[]')
			         FROM (SELECT card, mean_score, id FROM finalists ORDER BY mean_score DESC NULLS LAST, id LIMIT $3 OFFSET $4) page),
			'pagination', jsonb_build_object('limit', $3::integer, 'offset', $4::bigint, 'total', (SELECT count(*) FROM finalists))
		) FROM posting`, postingID, companyID, limit, offset, rejected).Scan(&page)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrOfferNotFound
	}
	return page, err
}
