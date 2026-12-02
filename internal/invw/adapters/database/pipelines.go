package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
)

type PipelineRepository struct {
	pool *pgxpool.Pool
}

func NewPipelineRepository(pool *pgxpool.Pool) *PipelineRepository {
	return &PipelineRepository{pool: pool}
}

func (r *PipelineRepository) Get(ctx context.Context, company, posting string) (domain.PipelineDraft, error) {
	var draft domain.PipelineDraft
	err := r.pool.QueryRow(ctx, `
		SELECT p.id::text, p.posting_id::text, v.id::text, v.version_number,
			p.published_version_id IS NOT DISTINCT FROM v.id
		FROM pipelines p JOIN job_postings j ON j.id = p.posting_id
		JOIN LATERAL (
			SELECT id, version_number FROM pipeline_versions
			WHERE pipeline_id = p.id ORDER BY version_number DESC LIMIT 1
		) v ON true
		WHERE p.posting_id = $1::text::uuid AND j.company_id = $2::text::uuid AND j.deleted_at IS NULL`,
		posting, company).Scan(&draft.ID, &draft.PostingID, &draft.VersionID, &draft.VersionNumber, &draft.Published)
	return draft, pipelineError(err)
}

func (r *PipelineRepository) Create(ctx context.Context, company, posting string) (domain.PipelineDraft, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.PipelineDraft{}, err
	}
	defer tx.Rollback(ctx)

	var attached bool
	err = tx.QueryRow(ctx, `
		SELECT pipeline_id IS NOT NULL FROM job_postings
		WHERE id = $1::text::uuid AND company_id = $2::text::uuid AND deleted_at IS NULL FOR UPDATE`, posting, company).Scan(&attached)
	if err != nil {
		return domain.PipelineDraft{}, pipelineError(err)
	}
	if attached {
		return domain.PipelineDraft{}, domain.ErrPipelineExists
	}

	draft := domain.PipelineDraft{PostingID: posting, VersionNumber: 1}
	err = tx.QueryRow(ctx, `
		INSERT INTO pipelines (id, posting_id, status) VALUES (gen_random_uuid(), $1::text::uuid, 'draft')
		ON CONFLICT (posting_id) DO NOTHING RETURNING id::text`, posting).Scan(&draft.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.PipelineDraft{}, domain.ErrPipelineExists
	}
	if err != nil {
		return domain.PipelineDraft{}, err
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO pipeline_versions (id, pipeline_id, version_number, is_published)
		VALUES (gen_random_uuid(), $1::text::uuid, 1, false) RETURNING id::text`, draft.ID).Scan(&draft.VersionID)
	if err != nil {
		return domain.PipelineDraft{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE job_postings SET pipeline_id = $1::text::uuid WHERE id = $2::text::uuid`, draft.ID, posting); err != nil {
		return domain.PipelineDraft{}, err
	}
	return draft, tx.Commit(ctx)
}

func (r *PipelineRepository) Publish(ctx context.Context, company, version string) error {
	return r.PublishRevision(ctx, company, version, nil)
}

func (r *PipelineRepository) PublishRevision(ctx context.Context, company, version string, expected *int64) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	published, err := pipelineVersion(ctx, tx, company, version, true)
	if err != nil {
		return err
	}
	var draft []byte
	var revision int64
	if err := tx.QueryRow(ctx, `SELECT graph_draft, graph_revision FROM pipeline_versions WHERE id=$1::uuid`, version).Scan(&draft, &revision); err != nil {
		return err
	}
	if expected != nil && revision != *expected {
		return ErrGraphConflict
	}
	if len(draft) > 0 && !published {
		issues, err := r.validateGraphDraft(ctx, tx, company, version, draft)
		if err != nil {
			return err
		}
		if len(issues) > 0 {
			return &GraphValidationError{Issues: issues}
		}
		var graph domain.Graph
		if err := json.Unmarshal(draft, &graph); err != nil {
			return &domain.InvalidPipelineError{Reason: "Complete all stage schedules before publishing."}
		}
		if len(graph.Stages) == 0 {
			return &domain.InvalidPipelineError{Reason: "Add at least one stage before publishing."}
		}
		if _, err := r.materializeGraph(ctx, tx, company, version, graph); err != nil {
			return err
		}
	}
	var active, hasEntry bool
	err = tx.QueryRow(ctx, `
		SELECT p.published_version_id IS NOT DISTINCT FROM v.id,
			EXISTS (SELECT 1 FROM pipeline_stages WHERE version_id = v.id AND stage_order = 1)
		FROM pipeline_versions v JOIN pipelines p ON p.id = v.pipeline_id
		WHERE v.id = $1::text::uuid`, version).Scan(&active, &hasEntry)
	if err != nil {
		return err
	}
	if active {
		return nil
	}
	if published {
		return domain.ErrPipelineLocked
	}
	if !hasEntry {
		return &domain.InvalidPipelineError{Reason: "Save at least one stage before publishing the pipeline."}
	}

	var pipeline string
	if err = tx.QueryRow(ctx, `SELECT p.id::text FROM pipelines p JOIN pipeline_versions v ON v.pipeline_id=p.id WHERE v.id=$1::uuid FOR UPDATE OF p`, version).Scan(&pipeline); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE pipeline_versions SET is_published=false,published_at=COALESCE(published_at,now()) WHERE pipeline_id=$1::uuid AND is_published=true`, pipeline); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE pipelines p SET published_version_id = v.id, status = 'published'
		FROM pipeline_versions v WHERE v.id = $1::text::uuid AND p.id = v.pipeline_id`, version)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrPipelineLocked
	}
	if _, err := tx.Exec(ctx, `
		UPDATE pipeline_versions SET is_published = true, published_at = now(), published_by = $2::text::uuid
		WHERE id = $1::text::uuid`, version, company); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *PipelineRepository) Stages(ctx context.Context, company, version string) ([]domain.Stage, error) {
	// Keep ownership and stage reads in one snapshot, including for an empty draft.
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err := pipelineVersion(ctx, tx, company, version, false); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		SELECT s.id::text, s.name, s.module_type, s.scheduled_start_at, s.scheduled_end_at,
			s.interview_configuration,s.advancement_rule,s.score_threshold,s.below_threshold_action,
			s.feedback_mode,
			ARRAY(SELECT tc.test_module_id::text FROM test_configurations tc WHERE tc.stage_id = s.id
				ORDER BY (tc.configuration->>'position')::integer),
			ARRAY(SELECT sg.interviewer_id::text FROM assessment_stage_graders sg WHERE sg.stage_id=s.id ORDER BY sg.interviewer_id)
		FROM pipeline_stages s WHERE s.version_id = $1::text::uuid
		ORDER BY s.stage_order`, version)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	stages := make([]domain.Stage, 0)
	for rows.Next() {
		var stage domain.Stage
		err := rows.Scan(&stage.ID, &stage.Name, &stage.Type, &stage.OpensAt, &stage.Deadline,
			&stage.Interview, &stage.Rule, &stage.ScoreThreshold, &stage.Below, &stage.FeedbackMode, &stage.ModuleIDs, &stage.GraderIDs)
		if err != nil {
			return nil, err
		}
		stages = append(stages, stage)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return stages, tx.Commit(ctx)
}

func (r *PipelineRepository) ReplaceStages(ctx context.Context, company, version string, stages []domain.Stage) ([]domain.Stage, error) {
	if err := domain.ValidateStages(stages); err != nil {
		return nil, err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	published, err := pipelineVersion(ctx, tx, company, version, true)
	if err != nil {
		return nil, err
	}
	if published {
		return nil, domain.ErrPipelineLocked
	}

	var graphDraft bool
	if err := tx.QueryRow(ctx, `SELECT graph_draft IS NOT NULL FROM pipeline_versions WHERE id=$1::uuid`, version).Scan(&graphDraft); err != nil {
		return nil, err
	}
	if graphDraft {
		return nil, domain.ErrPipelineLocked
	}
	var linked bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM stage_transitions WHERE pipeline_version_id=$1::uuid)`, version).Scan(&linked); err != nil {
		return nil, err
	}
	if linked {
		return nil, domain.ErrPipelineLocked
	}
	definitions := make(map[string]domain.Definition)
	for _, stage := range stages {
		stageNeedsHumanGrader := false
		if stage.Interview != nil {
			if err := validateInterviewers(ctx, tx, company, stage.Interview.InterviewerIDs); err != nil {
				return nil, err
			}
		}
		if err := validateInterviewers(ctx, tx, company, stage.GraderIDs); err != nil {
			return nil, err
		}
		for _, id := range stage.ModuleIDs {
			definition, exists := definitions[id]
			if !exists {
				var err error
				definition, err = moduleSnapshot(ctx, tx, company, id)
				if err != nil {
					return nil, err
				}
				definitions[id] = definition
			}
			stageNeedsHumanGrader = stageNeedsHumanGrader || definition.NeedsHumanGrader()
		}
		if stageNeedsHumanGrader && len(stage.GraderIDs) == 0 {
			return nil, &domain.InvalidPipelineError{Reason: fmt.Sprintf("stage %q needs at least one assigned grader", stage.Name)}
		}
	}

	if _, err := tx.Exec(ctx, `DELETE FROM stage_transitions WHERE pipeline_version_id=$1::uuid`, version); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM test_configurations WHERE stage_id IN
			(SELECT id FROM pipeline_stages WHERE version_id = $1::text::uuid)`, version); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM pipeline_stages WHERE version_id = $1::text::uuid`, version); err != nil {
		return nil, err
	}
	for i := range stages {
		if err := insertStage(ctx, tx, company, version, i+1, &stages[i], definitions); err != nil {
			return nil, err
		}
	}
	return stages, tx.Commit(ctx)
}

func pipelineVersion(ctx context.Context, tx pgx.Tx, company, version string, lock bool) (bool, error) {
	query := `
		SELECT COALESCE(v.is_published, false) OR v.published_at IS NOT NULL OR p.published_version_id IS NOT DISTINCT FROM v.id
		FROM pipeline_versions v JOIN pipelines p ON p.id = v.pipeline_id
		JOIN job_postings j ON j.id = p.posting_id
		WHERE v.id = $1::text::uuid AND j.company_id = $2::text::uuid AND j.deleted_at IS NULL`
	if lock {
		query += " FOR UPDATE OF v"
	}
	var published bool
	if err := tx.QueryRow(ctx, query, version, company).Scan(&published); err != nil {
		return false, pipelineError(err)
	}

	return published, nil
}

func moduleSnapshot(ctx context.Context, tx pgx.Tx, company, id string) (domain.Definition, error) {
	module, err := scanModule(tx.QueryRow(ctx, `
		SELECT `+moduleColumns+` FROM modules WHERE id = $1::text::uuid
			AND (company_id = $2::text::uuid OR (platform_template AND published)) AND authoring_definition IS NOT NULL FOR SHARE`, id, company))
	if errors.Is(err, domain.ErrModuleNotFound) {
		return domain.Definition{}, &domain.InvalidPipelineError{Reason: fmt.Sprintf("module %s is unavailable to this company", id)}
	}
	if err != nil {
		return domain.Definition{}, err
	}
	if module.Published || module.CopiedFrom != nil {
		return module.Definition, nil
	}
	if err := prepareModuleDefinition(ctx, tx, company, &module.Definition); err != nil {
		var invalid *domain.InvalidModuleError
		if errors.As(err, &invalid) {
			return domain.Definition{}, &domain.InvalidPipelineError{Reason: fmt.Sprintf("module %s: %s", id, invalid.Reason)}
		}
		return domain.Definition{}, err
	}
	return module.Definition, nil
}

func validateInterviewers(ctx context.Context, tx pgx.Tx, company string, ids []string) error {
	var count int
	err := tx.QueryRow(ctx, `
		SELECT count(*) FROM interviewers WHERE company_id = $1::text::uuid
			AND id::text = ANY($2::text[]) AND account_status='active' AND deleted_at IS NULL AND deactivated_at IS NULL`, company, ids).Scan(&count)
	if err == nil && count != len(ids) {
		return &domain.InvalidPipelineError{Reason: "every interviewer must be active and belong to this company"}
	}
	return err
}

func insertStage(ctx context.Context, tx pgx.Tx, company, version string, position int, stage *domain.Stage, definitions map[string]domain.Definition) error {
	rule := "completion"
	var threshold *int
	if stage.Interview != nil {
		rule = "manual"
		if !stage.Interview.Behavioral {
			rule = "threshold"
			threshold = stage.Interview.Threshold
		}
	}
	if stage.Rule != "" {
		rule = stage.Rule
		if stage.ScoreThreshold != nil {
			threshold = stage.ScoreThreshold
		}
	}
	err := tx.QueryRow(ctx, `
		INSERT INTO pipeline_stages (id, version_id, name, module_type, stage_order,
			scheduled_start_at, scheduled_end_at, interview_configuration, advancement_rule,
			score_threshold, feedback_mode)
		VALUES (gen_random_uuid(), $1::text::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id::text`, version, stage.Name, stage.Type, position,
		stage.OpensAt, stage.Deadline, stage.Interview, rule, threshold, feedbackMode(stage.FeedbackMode)).Scan(&stage.ID)
	if err != nil {
		return err
	}
	below := stage.Below
	if below == "" {
		below = "hold"
	}
	if _, err := tx.Exec(ctx, `UPDATE pipeline_stages SET below_threshold_action=$2 WHERE id=$1::uuid`, stage.ID, below); err != nil {
		return err
	}
	for i, id := range stage.ModuleIDs {
		_, err := tx.Exec(ctx, `
			INSERT INTO test_configurations (id, stage_id, test_module_id, active_time_limit, completion_window, configuration)
			VALUES (gen_random_uuid(), $1::text::uuid, $2::text::uuid, make_interval(mins => $3), make_interval(days => $4),
				jsonb_build_object('position', $5::integer, 'definition', $6::jsonb))`,
			stage.ID, id, definitions[id].ActiveMinutes, definitions[id].CompletionWindowDays, i, definitions[id])
		if err != nil {
			return err
		}
	}
	for _, graderID := range stage.GraderIDs {
		if _, err := tx.Exec(ctx, `INSERT INTO assessment_stage_graders(stage_id,interviewer_id,assigned_by_company_id)
			VALUES($1::uuid,$2::uuid,$3::uuid)`, stage.ID, graderID, company); err != nil {
			return err
		}
	}
	return nil
}

func feedbackMode(mode string) string {
	switch mode {
	case "human", "ai", "ai_with_approval":
		return mode
	default:
		return "ai_with_approval"
	}
}

func pipelineError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrPipelineNotFound
	}
	return err
}

// NewDraft copies immutable snapshots; candidates keep their current version.
func (r *PipelineRepository) NewDraft(ctx context.Context, company, posting string) (domain.PipelineDraft, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.PipelineDraft{}, err
	}
	defer tx.Rollback(ctx)
	d := domain.PipelineDraft{PostingID: posting}
	var previous string
	err = tx.QueryRow(ctx, `SELECT p.id::text FROM pipelines p JOIN job_postings j ON j.id=p.posting_id WHERE p.posting_id=$1::text::uuid AND j.company_id=$2::text::uuid AND j.deleted_at IS NULL FOR UPDATE OF p`, posting, company).Scan(&d.ID)
	if err != nil {
		return d, pipelineError(err)
	}
	var published bool
	err = tx.QueryRow(ctx, `SELECT v.id::text,v.version_number,v.published_at IS NOT NULL OR COALESCE(v.is_published,false) OR p.published_version_id IS NOT DISTINCT FROM v.id FROM pipeline_versions v JOIN pipelines p ON p.id=v.pipeline_id WHERE v.pipeline_id=$1::text::uuid ORDER BY v.version_number DESC LIMIT 1`, d.ID).Scan(&previous, &d.VersionNumber, &published)
	if err != nil {
		return d, err
	}
	if !published {
		d.VersionID = previous
		return d, tx.Commit(ctx)
	}
	d.VersionNumber++
	err = tx.QueryRow(ctx, `INSERT INTO pipeline_versions(id,pipeline_id,version_number,is_published,previous_version_id) VALUES(gen_random_uuid(),$1::text::uuid,$2,false,$3::text::uuid) RETURNING id::text`, d.ID, d.VersionNumber, previous).Scan(&d.VersionID)
	if err != nil {
		return d, err
	}
	// The temporary map exists only within this transaction and connection.
	if _, err = tx.Exec(ctx, `CREATE TEMP TABLE pipeline_copy_ids ON COMMIT DROP AS SELECT id AS old_id,gen_random_uuid() AS new_id FROM pipeline_stages WHERE version_id=$1::text::uuid`, previous); err != nil {
		return d, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO pipeline_stages(id,version_id,name,module_type,advancement_rule,score_threshold,below_threshold_action,feedback_mode,scheduled_start_at,scheduled_end_at,position_x,position_y,stage_order,interview_configuration)
 SELECT m.new_id,$1::text::uuid,s.name,s.module_type,s.advancement_rule,s.score_threshold,s.below_threshold_action,s.feedback_mode,s.scheduled_start_at,s.scheduled_end_at,s.position_x,s.position_y,s.stage_order,s.interview_configuration FROM pipeline_stages s JOIN pipeline_copy_ids m ON m.old_id=s.id`, d.VersionID); err != nil {
		return d, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO test_configurations(id,stage_id,test_module_id,active_time_limit,completion_window,configuration) SELECT gen_random_uuid(),m.new_id,t.test_module_id,t.active_time_limit,t.completion_window,t.configuration FROM test_configurations t JOIN pipeline_copy_ids m ON m.old_id=t.stage_id`); err != nil {
		return d, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO assessment_stage_graders(stage_id,interviewer_id,assigned_by_company_id)
		SELECT m.new_id,g.interviewer_id,g.assigned_by_company_id FROM assessment_stage_graders g
		JOIN pipeline_copy_ids m ON m.old_id=g.stage_id`); err != nil {
		return d, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO stage_transitions(id,pipeline_version_id,from_stage_id,to_stage_id) SELECT gen_random_uuid(),$1::text::uuid,a.new_id,b.new_id FROM stage_transitions t JOIN pipeline_copy_ids a ON a.old_id=t.from_stage_id JOIN pipeline_copy_ids b ON b.old_id=t.to_stage_id WHERE t.pipeline_version_id=$2::text::uuid`, d.VersionID, previous); err != nil {
		return d, err
	}
	return d, tx.Commit(ctx)
}
