package database

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
)

type PipelineMigrationStagePreview struct {
	SourceStageID                 string  `json:"sourceStageId"`
	SourceStageName               string  `json:"sourceStageName"`
	Type                          string  `json:"type"`
	ActiveCandidateCount          int     `json:"activeCandidateCount"`
	SuggestedDestinationStageID   *string `json:"suggestedDestinationStageId,omitempty"`
	SuggestedDestinationStageName *string `json:"suggestedDestinationStageName,omitempty"`
	RequiresManagerMapping        bool    `json:"requiresManagerMapping"`
}

type PipelineMigrationAddedStage struct {
	StageID string `json:"stageId"`
	Name    string `json:"name"`
	Type    string `json:"type"`
}

type PipelineMigrationPreview struct {
	VersionID             string                          `json:"versionId"`
	VersionNumber         int                             `json:"versionNumber"`
	PreviousVersionID     *string                         `json:"previousVersionId,omitempty"`
	PreviousVersionNumber *int                            `json:"previousVersionNumber,omitempty"`
	ActiveCandidateCount  int                             `json:"activeCandidateCount"`
	SourceStages          []PipelineMigrationStagePreview `json:"sourceStages"`
	AddedStages           []PipelineMigrationAddedStage   `json:"addedStages"`
}

type migrationStageSnapshot struct {
	ID, Name, Type, AdvancementRule, BelowThresholdAction, FeedbackMode string
	Order                                                               int
	ScoreThreshold                                                      *int
	Interview, Modules                                                  json.RawMessage
}

// MigrationPreview reports stable stage matches and candidates who would need
// a manager placement decision. It is read-only; applications stay pinned.
func (r *PipelineRepository) MigrationPreview(ctx context.Context, company, version string) (PipelineMigrationPreview, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return PipelineMigrationPreview{}, err
	}
	defer tx.Rollback(ctx)
	if _, err := pipelineVersion(ctx, tx, company, version, false); err != nil {
		return PipelineMigrationPreview{}, err
	}
	preview := PipelineMigrationPreview{VersionID: version, SourceStages: []PipelineMigrationStagePreview{}, AddedStages: []PipelineMigrationAddedStage{}}
	var previous *string
	var previousNumber *int
	if err := tx.QueryRow(ctx, `SELECT v.version_number,pv.id::text,pv.version_number
		FROM pipeline_versions v LEFT JOIN pipeline_versions pv ON pv.id=v.previous_version_id
		WHERE v.id=$1::uuid`, version).Scan(&preview.VersionNumber, &previous, &previousNumber); err != nil {
		return PipelineMigrationPreview{}, err
	}
	preview.PreviousVersionID, preview.PreviousVersionNumber = previous, previousNumber
	targetStages, err := readMigrationStageSnapshots(ctx, tx, version)
	if err != nil {
		return PipelineMigrationPreview{}, err
	}
	if previous == nil {
		for _, stage := range targetStages {
			preview.AddedStages = append(preview.AddedStages, PipelineMigrationAddedStage{StageID: stage.ID, Name: stage.Name, Type: stage.Type})
		}
		return preview, tx.Commit(ctx)
	}
	sourceStages, err := readMigrationStageSnapshots(ctx, tx, *previous)
	if err != nil {
		return PipelineMigrationPreview{}, err
	}
	activeCounts := map[string]int{}
	if err := tx.QueryRow(ctx, `SELECT count(DISTINCT pe.application_id)
		FROM pipeline_executions pe JOIN applications a ON a.id=pe.application_id
		JOIN job_postings j ON j.id=a.posting_id
		WHERE pe.pipeline_version_id=$1::uuid AND pe.status='active' AND j.company_id=$2::uuid AND a.status='admitted'`,
		*previous, company).Scan(&preview.ActiveCandidateCount); err != nil {
		return PipelineMigrationPreview{}, err
	}
	rows, err := tx.Query(ctx, `SELECT se.stage_id::text,count(DISTINCT pe.application_id)
		FROM stage_executions se JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
		JOIN applications a ON a.id=pe.application_id JOIN job_postings j ON j.id=a.posting_id
		WHERE pe.pipeline_version_id=$1::uuid AND pe.status='active' AND a.status='admitted' AND j.company_id=$2::uuid
			AND se.status IN ('available','in_progress','pending_grading','held')
		GROUP BY se.stage_id`, *previous, company)
	if err != nil {
		return PipelineMigrationPreview{}, err
	}
	for rows.Next() {
		var stageID string
		var count int
		if err := rows.Scan(&stageID, &count); err != nil {
			rows.Close()
			return PipelineMigrationPreview{}, err
		}
		activeCounts[stageID] = count
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return PipelineMigrationPreview{}, err
	}
	rows.Close()
	matchedTargets := map[string]bool{}
	for _, source := range sourceStages {
		item := PipelineMigrationStagePreview{
			SourceStageID: source.ID, SourceStageName: source.Name, Type: source.Type,
			ActiveCandidateCount: activeCounts[source.ID],
		}
		for _, target := range targetStages {
			if sameMigrationStage(source, target) {
				destination := target.ID
				destinationName := target.Name
				item.SuggestedDestinationStageID = &destination
				item.SuggestedDestinationStageName = &destinationName
				matchedTargets[target.ID] = true
				break
			}
		}
		item.RequiresManagerMapping = item.ActiveCandidateCount > 0 && item.SuggestedDestinationStageID == nil
		preview.SourceStages = append(preview.SourceStages, item)
	}
	for _, target := range targetStages {
		if !matchedTargets[target.ID] {
			preview.AddedStages = append(preview.AddedStages, PipelineMigrationAddedStage{StageID: target.ID, Name: target.Name, Type: target.Type})
		}
	}
	return preview, tx.Commit(ctx)
}

func readMigrationStageSnapshots(ctx context.Context, tx pgx.Tx, version string) ([]migrationStageSnapshot, error) {
	rows, err := tx.Query(ctx, `SELECT s.id::text,s.name,s.module_type,s.stage_order,s.advancement_rule,s.score_threshold,
		s.below_threshold_action,s.feedback_mode,s.interview_configuration,
		coalesce((SELECT jsonb_agg(jsonb_build_object('moduleId',tc.test_module_id,'activeTimeLimit',tc.active_time_limit,
			'completionWindow',tc.completion_window,'configuration',tc.configuration)
			ORDER BY (tc.configuration->>'position')::integer,tc.id)
			FROM test_configurations tc WHERE tc.stage_id=s.id),'[]'::jsonb)
		FROM pipeline_stages s WHERE s.version_id=$1::uuid ORDER BY s.stage_order,s.id`, version)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	stages := make([]migrationStageSnapshot, 0)
	for rows.Next() {
		var stage migrationStageSnapshot
		if err := rows.Scan(&stage.ID, &stage.Name, &stage.Type, &stage.Order, &stage.AdvancementRule,
			&stage.ScoreThreshold, &stage.BelowThresholdAction, &stage.FeedbackMode, &stage.Interview, &stage.Modules); err != nil {
			return nil, err
		}
		stages = append(stages, stage)
	}
	return stages, rows.Err()
}

func sameMigrationStage(left, right migrationStageSnapshot) bool {
	if left.Name != right.Name || left.Type != right.Type || left.AdvancementRule != right.AdvancementRule ||
		left.BelowThresholdAction != right.BelowThresholdAction || left.FeedbackMode != right.FeedbackMode ||
		!sameInt(left.ScoreThreshold, right.ScoreThreshold) || string(left.Interview) != string(right.Interview) ||
		string(left.Modules) != string(right.Modules) {
		return false
	}
	if left.ID == "" || right.ID == "" {
		return false
	}
	return true
}

func sameInt(left, right *int) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}
