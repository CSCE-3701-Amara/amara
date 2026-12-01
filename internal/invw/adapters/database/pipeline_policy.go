package database

import (
	"context"
	"errors"

	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
	"github.com/jackc/pgx/v5"
)

func (r *PipelineRepository) GetPolicy(ctx context.Context, company, pipeline string) (domain.Pipeline, error) {
	return scanPipeline(r.pool.QueryRow(ctx, `SELECT p.id::text,p.posting_id::text,p.anonymity_enabled,
		p.identity_reveal_point,p.reveal_stage_id::text,p.rejection_feedback_mode,
		p.published_version_id::text,p.status,p.created_at,p.updated_at
		FROM pipelines p JOIN job_postings j ON j.id=p.posting_id
		WHERE p.id=$1::uuid AND j.company_id=$2::uuid AND j.deleted_at IS NULL`, pipeline, company))
}

func (r *PipelineRepository) UpdatePolicy(ctx context.Context, company, pipeline string, update domain.PipelinePolicyUpdate) (domain.Pipeline, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Pipeline{}, err
	}
	defer tx.Rollback(ctx)

	current, err := scanPipeline(tx.QueryRow(ctx, `SELECT p.id::text,p.posting_id::text,p.anonymity_enabled,
		p.identity_reveal_point,p.reveal_stage_id::text,p.rejection_feedback_mode,
		p.published_version_id::text,p.status,p.created_at,p.updated_at
		FROM pipelines p JOIN job_postings j ON j.id=p.posting_id
		WHERE p.id=$1::uuid AND j.company_id=$2::uuid AND j.deleted_at IS NULL FOR UPDATE OF p`, pipeline, company))
	if err != nil {
		return domain.Pipeline{}, err
	}
	previousAnonymity, previousPoint, previousStage := current.AnonymityEnabled, current.IdentityRevealPoint, current.RevealStageID
	if update.AnonymityEnabled != nil {
		current.AnonymityEnabled = *update.AnonymityEnabled
	}
	if update.IdentityRevealSet {
		current.IdentityRevealPoint = update.IdentityRevealPoint
	}
	if update.RevealStageSet {
		current.RevealStageID = update.RevealStageID
	}
	if update.RejectionFeedbackMode != nil {
		current.RejectionFeedbackMode = *update.RejectionFeedbackMode
	}
	if current.RejectionFeedbackMode != "human" && current.RejectionFeedbackMode != "ai" && current.RejectionFeedbackMode != "ai_with_approval" {
		return domain.Pipeline{}, &domain.InvalidPipelineError{Reason: "Choose a supported rejection-feedback mode."}
	}
	identityChanged := previousAnonymity != current.AnonymityEnabled || !sameOptional(previousPoint, current.IdentityRevealPoint) || !sameOptional(previousStage, current.RevealStageID)
	if identityChanged {
		var hasExecutions bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pipeline_executions pe
			JOIN pipeline_versions v ON v.id=pe.pipeline_version_id WHERE v.pipeline_id=$1::uuid)`, pipeline).Scan(&hasExecutions); err != nil {
			return domain.Pipeline{}, err
		}
		if hasExecutions {
			return domain.Pipeline{}, domain.ErrPipelinePolicyConflict
		}
	}
	if current.AnonymityEnabled {
		if current.IdentityRevealPoint == nil || (*current.IdentityRevealPoint != "stage" && *current.IdentityRevealPoint != "finalist") {
			return domain.Pipeline{}, &domain.InvalidPipelineError{Reason: "Choose a stage or finalist identity-reveal point."}
		}
		if (*current.IdentityRevealPoint == "stage") != (current.RevealStageID != nil) {
			return domain.Pipeline{}, &domain.InvalidPipelineError{Reason: "A stage reveal point requires a stage ID; a finalist reveal point does not."}
		}
		if err := validateIdentityRevealPath(ctx, tx, pipeline, *current.IdentityRevealPoint, current.RevealStageID); err != nil {
			return domain.Pipeline{}, err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE pipelines SET anonymity_enabled=$2,identity_reveal_point=$3,
		reveal_stage_id=$4::uuid,rejection_feedback_mode=$5,updated_at=statement_timestamp()
		WHERE id=$1::uuid`, pipeline, current.AnonymityEnabled, current.IdentityRevealPoint,
		current.RevealStageID, current.RejectionFeedbackMode); err != nil {
		return domain.Pipeline{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Pipeline{}, err
	}
	return r.GetPolicy(ctx, company, pipeline)
}

func scanPipeline(row pgx.Row) (domain.Pipeline, error) {
	var pipeline domain.Pipeline
	err := row.Scan(&pipeline.ID, &pipeline.PostingID, &pipeline.AnonymityEnabled,
		&pipeline.IdentityRevealPoint, &pipeline.RevealStageID, &pipeline.RejectionFeedbackMode,
		&pipeline.PublishedVersionID, &pipeline.Status, &pipeline.CreatedAt, &pipeline.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Pipeline{}, domain.ErrPipelineNotFound
	}
	return pipeline, err
}

func sameOptional(left, right *string) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func validateIdentityRevealPath(ctx context.Context, tx pgx.Tx, pipeline, point string, revealStageID *string) error {
	var version string
	if err := tx.QueryRow(ctx, `SELECT coalesce(p.published_version_id,
		(SELECT v.id FROM pipeline_versions v WHERE v.pipeline_id=p.id ORDER BY v.version_number DESC LIMIT 1))::text
		FROM pipelines p WHERE p.id=$1::uuid`, pipeline).Scan(&version); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrPipelineNotFound
		}
		return err
	}
	if version == "" {
		return &domain.InvalidPipelineError{Reason: "Save pipeline stages before configuring identity reveal."}
	}
	rows, err := tx.Query(ctx, `SELECT s.id::text,s.module_type,
		(s.module_type='live_interview' OR EXISTS (
			SELECT 1 FROM test_configurations tc
			WHERE tc.stage_id=s.id AND tc.configuration #>> '{definition,type}'='recorded_video')) AS incompatible
		FROM pipeline_stages s WHERE s.version_id=$1::uuid ORDER BY s.stage_order,s.id`, version)
	if err != nil {
		return err
	}
	type stageInfo struct {
		id, kind     string
		incompatible bool
	}
	stages := make([]stageInfo, 0)
	byID := make(map[string]stageInfo)
	for rows.Next() {
		var stage stageInfo
		if err := rows.Scan(&stage.id, &stage.kind, &stage.incompatible); err != nil {
			rows.Close()
			return err
		}
		stages = append(stages, stage)
		byID[stage.id] = stage
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if len(stages) == 0 {
		return &domain.InvalidPipelineError{Reason: "Save at least one stage before configuring identity reveal."}
	}
	if point == "stage" {
		if revealStageID == nil {
			return &domain.InvalidPipelineError{Reason: "Choose the stage where identity is revealed."}
		}
		reveal, ok := byID[*revealStageID]
		if !ok {
			return &domain.InvalidPipelineError{Reason: "The identity-reveal stage must belong to the pipeline."}
		}
		if reveal.incompatible {
			return &domain.InvalidPipelineError{Reason: "Identity must be revealed before live interviews and video responses."}
		}
	}
	rows, err = tx.Query(ctx, `SELECT from_stage_id::text,to_stage_id::text FROM stage_transitions WHERE pipeline_version_id=$1::uuid
		UNION ALL
		SELECT previous.id::text,next.id::text FROM pipeline_stages previous JOIN pipeline_stages next
			ON next.version_id=previous.version_id AND next.stage_order=previous.stage_order+1
		WHERE previous.version_id=$1::uuid AND NOT EXISTS(SELECT 1 FROM stage_transitions WHERE pipeline_version_id=$1::uuid)`, version)
	if err != nil {
		return err
	}
	adj := make(map[string][]string, len(stages))
	indegree := make(map[string]int, len(stages))
	for rows.Next() {
		var from, to string
		if err := rows.Scan(&from, &to); err != nil {
			rows.Close()
			return err
		}
		adj[from] = append(adj[from], to)
		indegree[to]++
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	type pathState struct {
		id       string
		revealed bool
	}
	queue := make([]pathState, 0, len(stages)*2)
	seen := make(map[pathState]bool, len(stages)*2)
	for _, stage := range stages {
		if indegree[stage.id] == 0 {
			root := pathState{id: stage.id}
			queue = append(queue, root)
			seen[root] = true
		}
	}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		stage := byID[current.id]
		if stage.incompatible && !current.revealed {
			return &domain.InvalidPipelineError{Reason: "Identity must be revealed before every live interview and video response on every path."}
		}
		revealed := current.revealed || (point == "stage" && current.id == *revealStageID)
		for _, next := range adj[current.id] {
			state := pathState{id: next, revealed: revealed}
			if !seen[state] {
				seen[state] = true
				queue = append(queue, state)
			}
		}
	}
	return nil
}
