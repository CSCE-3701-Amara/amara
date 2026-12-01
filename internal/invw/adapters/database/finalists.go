package database

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
)

func (r *OfferRepository) ListFinalists(ctx context.Context, companyID, postingID string, limit, offset int, rejected bool, stageIDs ...string) (json.RawMessage, error) {
	stageID := ""
	if len(stageIDs) > 0 {
		stageID = stageIDs[0]
	}
	var page json.RawMessage
	err := r.pool.QueryRow(ctx, `
		WITH posting AS (
			SELECT id FROM job_postings
			WHERE id = $1::text::uuid AND company_id = $2::text::uuid AND deleted_at IS NULL
		), stage_score_rows AS (
			SELECT pe.application_id, ps.id AS stage_id, ps.name AS stage_name, ps.stage_order,
			       se.status, coalesce(attempt.final_score, se.score, i.score) AS score
			FROM posting p JOIN applications a ON a.posting_id = p.id
			JOIN pipeline_executions pe ON pe.application_id = a.id
			JOIN stage_executions se ON se.pipeline_execution_id = pe.id
			JOIN pipeline_stages ps ON ps.id = se.stage_id
			LEFT JOIN assessment_attempts attempt ON attempt.stage_execution_id = se.id AND attempt.status = 'scored'
			LEFT JOIN interviews i ON i.stage_execution_id = se.id AND i.status = 'completed'
			WHERE se.status IN ('passed','rejected','held')
		), stage_percentiles AS (
			SELECT application_id, stage_id,
			       round(100*cume_dist() OVER (PARTITION BY stage_id ORDER BY score)) AS percentile
			FROM stage_score_rows WHERE score IS NOT NULL
		), finalists AS (
			SELECT a.id, stages.mean_score, stages.selected_score,
			       jsonb_build_object(
					'applicationId', a.id,
					'anonymousIdentifier', coalesce(pe.anonymous_identifier, md5(a.id::text || ':finalist')::uuid),
					'stages', stages.items, 'meanScore', stages.mean_score,
					'strengths', stages.strengths, 'areasForDevelopment', stages.areas_for_development,
					'insightsAreSystemGenerated', stages.mean_score IS NOT NULL,
					'rejectionExecutionId', CASE WHEN $5::boolean THEN pe.id END
			       ) || CASE WHEN revealed.id IS NOT NULL AND c.deleted_at IS NULL
					THEN jsonb_build_object('identity', jsonb_build_object('candidateId', c.id, 'name', c.name))
					ELSE '{}'::jsonb END AS card
			FROM posting p JOIN applications a ON a.posting_id = p.id
			JOIN job_postings j ON j.id=a.posting_id
			JOIN candidates c ON c.id = a.cand_id
			LEFT JOIN pipeline_executions pe ON pe.application_id = a.id
			LEFT JOIN identity_reveal_records revealed ON revealed.application_id = a.id AND revealed.candidate_id = a.cand_id AND revealed.revealed_by = j.company_id
			CROSS JOIN LATERAL (
				SELECT avg(scored.score) AS mean_score,
				       max(scored.score) FILTER (WHERE scored.stage_id = nullif($6, '')::uuid) AS selected_score,
				       coalesce(jsonb_agg(
						jsonb_build_object('stageId', scored.stage_id, 'stageName', scored.stage_name,
							'status', scored.status, 'score', scored.score, 'percentile', scored.percentile)
						ORDER BY scored.stage_order, scored.stage_id), '[]') AS items,
				       coalesce(jsonb_agg(format('%s scored %s/100 (at or above the candidate mean of %s/100)',
					scored.stage_name, scored.score::integer, round(scored.mean_score, 1))
						ORDER BY scored.stage_order, scored.stage_id)
						FILTER (WHERE scored.score IS NOT NULL AND scored.score >= scored.mean_score), '[]') AS strengths,
				       coalesce(jsonb_agg(format('%s scored %s/100 (below the candidate mean of %s/100)',
					scored.stage_name, scored.score::integer, round(scored.mean_score, 1))
						ORDER BY scored.stage_order, scored.stage_id)
						FILTER (WHERE scored.score IS NOT NULL AND scored.score < scored.mean_score), '[]') AS areas_for_development
				FROM (
					SELECT score_row.application_id, score_row.stage_id, score_row.stage_name, score_row.stage_order,
						score_row.status, score_row.score, percentile.percentile,
						avg(score_row.score) OVER () AS mean_score
					FROM stage_score_rows score_row
					LEFT JOIN stage_percentiles percentile USING (application_id, stage_id)
					WHERE score_row.application_id = a.id AND score_row.status = 'passed'
				) scored
			) stages
			WHERE (NOT $5::boolean AND a.status = 'finalist') OR
			      ($5::boolean AND a.status = 'rejected' AND pe.finalist_rejection_reason IS NOT NULL)
		)
		SELECT jsonb_build_object(
			'data', (SELECT coalesce(jsonb_agg(card ORDER BY selected_score DESC NULLS LAST, mean_score DESC NULLS LAST, id), '[]')
			         FROM (SELECT card, mean_score, selected_score, id FROM finalists
			               ORDER BY CASE WHEN $6 <> '' THEN selected_score END DESC NULLS LAST,
			                        mean_score DESC NULLS LAST, id LIMIT $3 OFFSET $4) page),
			'pagination', jsonb_build_object('limit', $3::integer, 'offset', $4::bigint, 'total', (SELECT count(*) FROM finalists))
		) FROM posting`, postingID, companyID, limit, offset, rejected, stageID).Scan(&page)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrOfferNotFound
	}
	return page, err
}
