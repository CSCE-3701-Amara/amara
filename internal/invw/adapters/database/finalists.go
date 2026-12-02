package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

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
			       ) || CASE WHEN policy.id IS NOT NULL
					AND (NOT COALESCE(policy.anonymity_enabled, FALSE) OR revealed.id IS NOT NULL)
					AND c.deleted_at IS NULL
					THEN jsonb_build_object('identity', jsonb_build_object('candidateId', c.id, 'name', c.name))
					ELSE '{}'::jsonb END AS card
			FROM posting p JOIN applications a ON a.posting_id = p.id
			JOIN job_postings j ON j.id=a.posting_id
			JOIN candidates c ON c.id = a.cand_id
			LEFT JOIN pipeline_executions pe ON pe.application_id = a.id
			LEFT JOIN pipeline_versions version ON version.id = pe.pipeline_version_id
			LEFT JOIN pipelines policy ON policy.id = version.pipeline_id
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

func (r *OfferRepository) GetApplicationScorecard(ctx context.Context, companyID, applicationID string) (json.RawMessage, error) {
	var scorecard json.RawMessage
	err := r.pool.QueryRow(ctx, `
		WITH selected AS (
			SELECT a.id, a.posting_id, a.cand_id, c.name, c.deleted_at,
			       policy.id IS NOT NULL AS policy_configured,
			       COALESCE(policy.anonymity_enabled, FALSE) AS anonymity_enabled,
			       reveal.id AS reveal_id, pe.id AS execution_id, pe.pipeline_version_id,
			       pe.anonymous_identifier, pe.finalist_rejection_reason
			FROM applications a
			JOIN job_postings j ON j.id = a.posting_id
			JOIN candidates c ON c.id = a.cand_id
			LEFT JOIN pipeline_executions pe ON pe.application_id = a.id
			LEFT JOIN pipeline_versions version ON version.id = pe.pipeline_version_id
			LEFT JOIN pipelines policy ON policy.id = version.pipeline_id
			LEFT JOIN identity_reveal_records reveal ON reveal.application_id = a.id
				AND reveal.candidate_id = a.cand_id AND reveal.revealed_by = j.company_id
			WHERE a.id = $1::uuid AND j.company_id = $2::uuid AND j.deleted_at IS NULL
		), all_stage_scores AS (
			SELECT a.id AS application_id, a.posting_id, pe.pipeline_version_id,
			       se.stage_id, ps.name AS stage_name, ps.stage_order, se.status,
			       COALESCE(attempt.final_score, se.score, interview.score) AS score
			FROM applications a
			JOIN pipeline_executions pe ON pe.application_id = a.id
			JOIN stage_executions se ON se.pipeline_execution_id = pe.id
			JOIN pipeline_stages ps ON ps.id = se.stage_id
			LEFT JOIN assessment_attempts attempt ON attempt.stage_execution_id = se.id AND attempt.status = 'scored'
			LEFT JOIN interviews interview ON interview.stage_execution_id = se.id AND interview.status = 'completed'
			JOIN selected ON selected.posting_id = a.posting_id
				AND selected.pipeline_version_id = pe.pipeline_version_id
		), scored_percentiles AS (
			SELECT application_id, stage_id,
			       round(100 * cume_dist() OVER (PARTITION BY stage_id ORDER BY score)) AS percentile
			FROM all_stage_scores WHERE score IS NOT NULL AND status IN ('passed', 'rejected', 'held')
		), candidate_stages AS (
			SELECT scores.application_id, scores.posting_id, scores.pipeline_version_id,
			       scores.stage_id, scores.stage_name, scores.stage_order, scores.status,
			       CASE WHEN scores.status IN ('passed', 'rejected', 'held') THEN scores.score END AS score,
			       percentile.percentile
			FROM all_stage_scores scores
			LEFT JOIN scored_percentiles percentile USING (application_id, stage_id)
			JOIN selected ON selected.id = scores.application_id
		), passed_stages AS (
			SELECT * FROM candidate_stages WHERE status = 'passed' AND score IS NOT NULL
		), insight_mean AS (
			SELECT avg(score) AS mean_score FROM passed_stages
		)
		SELECT jsonb_build_object(
			'applicationId', selected.id,
			'anonymousIdentifier', COALESCE(selected.anonymous_identifier,
				md5(selected.id::text || ':scorecard')::uuid),
			'rejectionExecutionId', CASE WHEN selected.finalist_rejection_reason IS NOT NULL
				THEN selected.execution_id END,
			'stages', COALESCE((
				SELECT jsonb_agg(jsonb_build_object(
					'stageId', stage_id, 'stageName', stage_name, 'status', status,
					'score', score, 'percentile', percentile
				) ORDER BY stage_order, stage_id)
				FROM candidate_stages
			), '[]'::jsonb),
			'meanScore', insight_mean.mean_score,
			'strengths', COALESCE((
				SELECT jsonb_agg(format('%s scored %s/100 (at or above the candidate mean of %s/100)',
					passed.stage_name, passed.score::integer, round(insight_mean.mean_score, 1))
					ORDER BY passed.stage_order, passed.stage_id)
				FROM passed_stages passed WHERE passed.score >= insight_mean.mean_score
			), '[]'::jsonb),
			'areasForDevelopment', COALESCE((
				SELECT jsonb_agg(format('%s scored %s/100 (below the candidate mean of %s/100)',
					passed.stage_name, passed.score::integer, round(insight_mean.mean_score, 1))
					ORDER BY passed.stage_order, passed.stage_id)
				FROM passed_stages passed WHERE passed.score < insight_mean.mean_score
			), '[]'::jsonb),
			'insightsAreSystemGenerated', insight_mean.mean_score IS NOT NULL
		) || CASE WHEN selected.deleted_at IS NULL AND selected.policy_configured
				AND (NOT selected.anonymity_enabled OR selected.reveal_id IS NOT NULL)
			THEN jsonb_build_object('identity', jsonb_build_object(
				'candidateId', selected.cand_id, 'name', selected.name))
			ELSE '{}'::jsonb END
		FROM selected CROSS JOIN insight_mean`, applicationID, companyID).Scan(&scorecard)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrOfferNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read application scorecard: %w", err)
	}
	return scorecard, nil
}
