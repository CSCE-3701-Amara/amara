package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
)

var ErrDecisionConflict = errors.New("stage is not eligible for this manual decision")

type advancementStage struct {
	application, pipeline, version, stage, candidate                                    string
	applicationStatus, pipelineStatus, status, rule, below, attempt, outcome, interview string
	threshold, score                                                                    *int
	submitted, behavioral, evaluated                                                    bool
	content                                                                             []struct {
		ModuleID  string `json:"module_id"`
		Questions []domain.Question
	}
	configuration struct {
		Modules []struct {
			ID            string
			Configuration struct{ Definition domain.Definition }
		}
	}
	evidence    []QuestionEvidence
	questionIDs map[string]string
}

func readAdvancement(ctx context.Context, tx pgx.Tx, id, company, stage string) (advancementStage, error) {
	var s advancementStage
	// The caller already locked the application. UC-010 commits evidence and
	// the outcome together, and a submitted attempt cannot become missed.
	err := tx.QueryRow(ctx, `
 SELECT a.id::text, pe.id::text, pe.pipeline_version_id::text, ps.id::text, a.cand_id::text,
 coalesce(a.status,''), pe.status, se.status, ps.advancement_rule, ps.below_threshold_action, ps.score_threshold,
 coalesce(t.id::text,''), coalesce(t.status,''), coalesce(i.outcome,''),
 t.submitted_at IS NOT NULL, coalesce((ps.interview_configuration->>'behavioral')::boolean,false),
 t.evaluated_at IS NOT NULL, coalesce(t.final_score,i.score),
 coalesce(t.selected_content,'[]'), coalesce(t.configuration_snapshot,'{}'), coalesce(t.final_evidence,'[]'),
 coalesce((SELECT jsonb_object_agg(q.module_ordinal || ':' || q.question_ordinal, q.id)
   FROM (SELECT t.id, t.selected_content) a
   CROSS JOIN LATERAL (`+snapshotQuestions+`) q), '{}')
 FROM stage_executions se
 JOIN pipeline_executions pe ON pe.id = se.pipeline_execution_id
 JOIN applications a ON a.id = pe.application_id
 JOIN job_postings j ON j.id = a.posting_id
 JOIN pipeline_stages ps ON ps.id = se.stage_id AND ps.version_id = pe.pipeline_version_id
 LEFT JOIN assessment_attempts t ON t.stage_execution_id = se.id
 -- UC-010 consumes interview records once scheduling and scorecard submission
 -- are connected. Until then an available interview stage awaits those records.
 LEFT JOIN interviews i ON i.stage_execution_id = se.id AND i.status = 'completed'
 WHERE se.id = $1::text::uuid AND ($2 = '' OR j.company_id::text = $2)
 AND ($3 = '' OR se.stage_id::text = $3)`, id, company, stage).Scan(&s.application, &s.pipeline, &s.version, &s.stage, &s.candidate,
		&s.applicationStatus, &s.pipelineStatus, &s.status, &s.rule, &s.below, &s.threshold,
		&s.attempt, &s.outcome, &s.interview, &s.submitted, &s.behavioral, &s.evaluated, &s.score,
		&s.content, &s.configuration, &s.evidence, &s.questionIDs)
	return s, err
}

type stageDecision struct {
	status, kind, reason string
	score                *int
}

func (s advancementStage) automaticDecision() stageDecision {
	if s.outcome == "missed" {
		return stageDecision{status: "rejected", kind: "missed", reason: "Missed module"}
	}
	if s.interview == "candidate_absent" || s.interview == "interviewer_absent" {
		return stageDecision{status: "held"}
	}
	if s.interview == "held" && s.score == nil {
		return stageDecision{status: "held"}
	}
	if !s.submitted && s.interview != "held" {
		return stageDecision{}
	}
	for _, module := range s.configuration.Modules {
		definition := module.Configuration.Definition
		if definition.Type == domain.Behavioral || definition.Behavioral {
			s.behavioral = true
		}
	}
	if s.attempt != "" && s.submitted && !s.evaluated {
		return stageDecision{status: "pending_grading", score: s.score}
	}
	if s.behavioral {
		return stageDecision{status: "held"}
	}

	// The external evaluator must call UC-010 FinalizeEvidence with trusted
	// per-question results. Until it is connected, coding attempts stay pending.
	coding, valid, passed := s.codingThreshold()
	if coding && !valid {
		return stageDecision{status: "pending_grading"}
	}
	if s.rule == "manual" {
		return stageDecision{status: "held", score: s.score}
	}
	if coding {
		if s.rule == "threshold" {
			if s.score == nil || s.threshold == nil {
				return stageDecision{status: "pending_grading"}
			}
			passed = passed && *s.score >= *s.threshold
		}
		return s.thresholdDecision(passed)
	}
	if s.rule == "threshold" {
		// Live scores are populated by UC-010 from submitted human scorecards.
		// The scorecard submission route is still unwired.
		if s.score == nil || s.threshold == nil || (s.attempt != "" && !s.evaluated) {
			return stageDecision{status: "pending_grading"}
		}
		return s.thresholdDecision(*s.score >= *s.threshold)
	}
	return stageDecision{status: "passed", kind: "completion", score: s.score}
}

func (s advancementStage) thresholdDecision(passed bool) stageDecision {
	if passed {
		return stageDecision{status: "passed", kind: "threshold", score: s.score}
	}
	if s.below == "reject" {
		return stageDecision{status: "rejected", kind: "threshold", reason: "Below threshold", score: s.score}
	}
	return stageDecision{status: "held", score: s.score}
}

func (s advancementStage) codingThreshold() (coding, valid, passed bool) {
	evidence := make(map[string]QuestionEvidence, len(s.evidence))
	for _, result := range s.evidence {
		evidence[result.QuestionID] = result
	}
	passed = true
	for index, module := range s.configuration.Modules {
		definition := module.Configuration.Definition
		if definition.Type != domain.Coding && definition.Type != domain.ProgrammingLanguage {
			continue
		}
		coding = true
		if !s.evaluated || s.outcome != "scored" ||
			index >= len(s.content) || s.content[index].ModuleID != module.ID {
			return true, false, false
		}
		if definition.MinimumTestsPassed == nil {
			if definition.Threshold == nil {
				return true, false, false
			}
			sum := 0.0
			for position, q := range s.content[index].Questions {
				e := evidence[s.questionIDs[fmt.Sprintf("%d:%d", index+1, position+1)]]
				if e.Score != nil {
					sum += float64(*e.Score)
					continue
				}
				if e.PassedCases == nil || e.TotalCases == nil || *e.TotalCases != len(q.TestCases) || *e.TotalCases == 0 || *e.PassedCases < 0 || *e.PassedCases > *e.TotalCases {
					return true, false, false
				}
				weight := q.TestCases[0].Weight
				for _, tc := range q.TestCases {
					if tc.Weight != weight {
						return true, false, false
					}
				}
				sum += math.Round(100 * float64(*e.PassedCases) / float64(*e.TotalCases))
			}
			if len(s.content[index].Questions) == 0 {
				return true, false, false
			}
			passed = passed && math.Round(sum/float64(len(s.content[index].Questions))) >= float64(*definition.Threshold)
			continue
		}
		count := 0
		for position, question := range s.content[index].Questions {
			result := evidence[s.questionIDs[fmt.Sprintf("%d:%d", index+1, position+1)]]
			if question.MinimumCasesPassed == nil || result.PassedCases == nil || result.TotalCases == nil ||
				*result.TotalCases != len(question.TestCases) || *result.PassedCases < 0 || *result.PassedCases > *result.TotalCases {
				return true, false, false
			}
			if *result.PassedCases >= *question.MinimumCasesPassed {
				count++
			}
		}
		passed = passed && count >= *definition.MinimumTestsPassed
	}
	return coding, true, passed
}

func applyAdvancement(ctx context.Context, tx pgx.Tx, id, actor string, s advancementStage, d stageDecision) error {
	if d.status == "" {
		return nil
	}
	if d.status == "held" || d.status == "pending_grading" {
		_, err := tx.Exec(ctx, `UPDATE stage_executions SET status=$3, score=$2
			WHERE id=$1::text::uuid AND (status,score) IS DISTINCT FROM ($3::text,$2::integer)`, id, d.score, d.status)
		return err
	}
	_, err := tx.Exec(ctx, `
 UPDATE stage_executions SET status=$2, score=$3, score_at_decision=$3,
 completed_at=now(), decision_type=$4, decided_by=nullif($5::text,'')::uuid, decided_at=now(), decision_reason=nullif($6::text,''),
 decision_history=decision_history || jsonb_build_array(jsonb_build_object(
  'candidateId',$7::text,'stageExecutionId',$1::text,'decision',CASE WHEN $2='passed' THEN 'pass' ELSE 'reject' END,
  'decisionType',$4::text,'decidedBy',nullif($5::text,''),'decidedAt',now(),'reason',nullif($6::text,''),'scoreAtDecision',$3::integer))
 WHERE id=$1::text::uuid`, id, d.status, d.score, d.kind, actor, d.reason, s.candidate)
	if err != nil {
		return err
	}
	if d.status == "passed" || d.status == "rejected" {
		if err := persistAssessmentResult(ctx, tx, s.attempt); err != nil {
			return err
		}
	}
	if d.status == "rejected" {
		// Persist the feedback work item on the existing pipeline record. Feedback
		// generation, approval and delivery are pending UC-INVW-009 integration.
		_, err = tx.Exec(ctx, `
   UPDATE pipeline_executions SET status='rejected',completed_at=now(),updated_at=now(),
    rejection_feedback=coalesce(rejection_feedback,jsonb_build_object('status','pending','stageExecutionId',$2::text))
   WHERE id=$1::text::uuid`, s.pipeline, id)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE stage_executions SET status='cancelled',completed_at=now()
   WHERE pipeline_execution_id=$1::text::uuid AND status IN ('locked','available','in_progress','pending_grading','held')`, s.pipeline)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE applications SET status='rejected',final_decision=false,updated_at=now() WHERE id=$1::text::uuid`, s.application)
		return err
	}

	_, err = tx.Exec(ctx, `
 INSERT INTO candidate_amarat (cand_id,amara_title,amara_description,module_id,company_id,application_id,
  source_stage_execution_id,definition_version,definition_snapshot,score,level,pass_decision)
 SELECT a.cand_id, amara.item->>'name', amara.item->>'description',(module.item->>'id')::uuid,j.company_id,a.id,se.id,
  coalesce(nullif(amara.item->>'version','')::int,1),amara.item,mapped.score,band.label,
  coalesce(se.decision_history->-1,'{}'::jsonb)||jsonb_build_object('evidence',coalesce(mapped.evidence,'[]'::jsonb))
 FROM stage_executions se
 JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
 JOIN applications a ON a.id=pe.application_id
 JOIN job_postings j ON j.id=a.posting_id
 JOIN assessment_attempts t ON t.stage_execution_id=se.id
 CROSS JOIN LATERAL jsonb_array_elements(COALESCE(NULLIF(t.configuration_snapshot->'modules', 'null'::jsonb), (
  SELECT jsonb_agg(jsonb_build_object('id',tc.test_module_id,'configuration',tc.configuration))
  FROM test_configurations tc WHERE tc.stage_id=se.stage_id
 ), '[]'::jsonb)) WITH ORDINALITY AS module(item,ordinal)
 CROSS JOIN LATERAL jsonb_array_elements(COALESCE(NULLIF(module.item#>'{configuration,definition,amarat}', 'null'::jsonb), '[]'::jsonb)) WITH ORDINALITY AS amara(item,ordinal)
 LEFT JOIN LATERAL (
  SELECT round(sum(points.score*points.weight)/nullif(sum(points.weight),0))::int AS score,
   coalesce(jsonb_agg(to_jsonb('Question '||points.question_ordinal::text||': '||left(points.prompt,160)||' ('||round(points.score)::text||'/100)')
    ORDER BY points.question_ordinal),'[]'::jsonb) AS evidence
  FROM (
   SELECT q.question_ordinal,q.question->>'prompt' AS prompt,
    coalesce(nullif(ev.item->>'score','')::numeric,
     CASE WHEN nullif(ev.item->>'totalCases','')::numeric>0
      THEN 100*(ev.item->>'passedCases')::numeric/(ev.item->>'totalCases')::numeric END) AS score,
    coalesce(nullif(q.question->>'points','')::numeric,1) AS weight
   FROM assessment_attempts a
   CROSS JOIN LATERAL (`+snapshotQuestions+`) q
   CROSS JOIN LATERAL jsonb_array_elements(a.final_evidence) ev(item)
   WHERE a.id=t.id AND q.module_ordinal=module.ordinal
    AND q.question->>'amara'=amara.item->>'name'
    AND (ev.item ? 'score' OR (ev.item ? 'passedCases' AND ev.item ? 'totalCases'))
  ) points WHERE points.score IS NOT NULL
 ) mapped ON true
 LEFT JOIN LATERAL (
  SELECT level.item->>'label' AS label FROM jsonb_array_elements(coalesce(amara.item->'levels','[]'::jsonb)) level(item)
  WHERE mapped.score BETWEEN (level.item->>'minimumScore')::int AND (level.item->>'maximumScore')::int LIMIT 1
 ) band ON true
 WHERE se.id=$1::text::uuid AND se.status='passed'`, id)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
 INSERT INTO candidate_amarat (cand_id,amara_title,amara_description,module_id,company_id,application_id,
  source_stage_execution_id,definition_version,definition_snapshot,score,level,pass_decision)
 SELECT a.cand_id,amara.item->>'name',amara.item->>'description',NULL::uuid,j.company_id,a.id,se.id,
  coalesce(nullif(amara.item->>'version','')::int,1),amara.item,mapped.score,band.label,
  coalesce(se.decision_history->-1,'{}'::jsonb)||jsonb_build_object('evidence',coalesce(mapped.evidence,'[]'::jsonb))
 FROM stage_executions se JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id
 JOIN applications a ON a.id=pe.application_id JOIN job_postings j ON j.id=a.posting_id
 JOIN pipeline_stages s ON s.id=se.stage_id
 CROSS JOIN LATERAL jsonb_array_elements(coalesce(s.interview_configuration->'amarat','[]'::jsonb)) WITH ORDINALITY AS amara(item,ordinal)
 LEFT JOIN LATERAL (
  SELECT round((avg((rating.value #>> '{}')::numeric)-1)*25)::int AS score,
   coalesce(jsonb_agg(to_jsonb('Interview criterion: '||left(criterion.item->>'description',160)||' ('||rating.value::text||'/5)')
    ORDER BY criterion.ordinality),'[]'::jsonb) AS evidence
  FROM interviews interview
  JOIN interviewer_assignments assignment ON assignment.interview_id=interview.id AND assignment.scorecard_status='submitted'
  JOIN interview_feedback feedback ON feedback.interview_id=interview.id AND feedback.interviewer_id=assignment.interviewer_id
  CROSS JOIN LATERAL jsonb_array_elements(interview.rubric_snapshot) WITH ORDINALITY AS criterion(item,ordinality)
  CROSS JOIN LATERAL jsonb_each(feedback.ratings) AS rating(key,value)
  WHERE interview.stage_execution_id=se.id AND feedback.submitted_at IS NOT NULL
   AND criterion.item->>'amara'=amara.item->>'name'
   AND rating.key='criterion-'||criterion.ordinality::text
 ) mapped ON true
 LEFT JOIN LATERAL (
  SELECT level.item->>'label' AS label FROM jsonb_array_elements(coalesce(amara.item->'levels','[]'::jsonb)) level(item)
  WHERE mapped.score BETWEEN (level.item->>'minimumScore')::int AND (level.item->>'maximumScore')::int LIMIT 1
 ) band ON true
 WHERE se.id=$1::uuid AND se.status='passed' AND s.module_type='live_interview'`, id)
	if err != nil {
		return err
	}

	// Older DAG versions use explicit links. Current linear versions store order.
	_, err = tx.Exec(ctx, `
 WITH links AS (
  SELECT from_stage_id AS source,to_stage_id AS target FROM stage_transitions WHERE pipeline_version_id=$2::text::uuid
  UNION ALL
  SELECT p.id,n.id FROM pipeline_stages p JOIN pipeline_stages n
   ON n.version_id=p.version_id AND n.stage_order=p.stage_order+1
  WHERE p.version_id=$2::text::uuid AND NOT EXISTS (
   SELECT 1 FROM stage_transitions WHERE pipeline_version_id=p.version_id)
 ), ready AS (
  SELECT n.id,n.scheduled_start_at,n.scheduled_end_at FROM pipeline_stages n
  WHERE n.version_id=$2::text::uuid
   AND EXISTS (SELECT 1 FROM links WHERE source=$3::text::uuid AND target=n.id)
   AND NOT EXISTS (
    SELECT 1 FROM links l WHERE l.target=n.id AND NOT EXISTS (
     SELECT 1 FROM stage_executions se WHERE se.pipeline_execution_id=$1::text::uuid
      AND se.stage_id=l.source AND se.status='passed'))
 )
 INSERT INTO stage_executions (id,pipeline_execution_id,stage_id,status,available_at,deadline)
 SELECT gen_random_uuid(),$1::text::uuid,id,'available',greatest(now(),scheduled_start_at),scheduled_end_at FROM ready
 ON CONFLICT (pipeline_execution_id,stage_id) DO UPDATE SET status='available',
  available_at=excluded.available_at,deadline=excluded.deadline WHERE stage_executions.status='locked'`,
		s.pipeline, s.version, s.stage)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
 WITH finished AS (
  UPDATE pipeline_executions pe SET status='completed',completed_at=now(),updated_at=now()
  WHERE pe.id=$1::text::uuid AND NOT EXISTS (
   SELECT 1 FROM pipeline_stages ps WHERE ps.version_id=pe.pipeline_version_id AND NOT EXISTS (
    SELECT 1 FROM stage_executions se WHERE se.pipeline_execution_id=pe.id AND se.stage_id=ps.id AND se.status='passed'))
  RETURNING application_id
 )
 UPDATE applications SET status='finalist',updated_at=now() WHERE id IN (SELECT application_id FROM finished)`, s.pipeline)
	if err != nil {
		return err
	}
	if err := recordReachedIdentityReveals(ctx, tx); err != nil {
		return err
	}
	return enqueueAdvancementNotices(ctx, tx, s.pipeline, s.stage)
}

func (s advancementStage) active() bool {
	if s.applicationStatus != "admitted" || s.pipelineStatus != "active" {
		return false
	}
	switch s.status {
	case "available", "in_progress", "pending_grading", "held", "missed":
		return true
	default:
		return false
	}
}

// ReconcileAdvancement consumes UC-010 outcomes through the worker's normal sweep.
func ReconcileAdvancement(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx, `
 SELECT se.id::text FROM stage_executions se
 JOIN pipeline_executions pe ON pe.id=se.pipeline_execution_id AND pe.status='active'
 LEFT JOIN assessment_attempts t ON t.stage_execution_id=se.id
 LEFT JOIN interviews i ON i.stage_execution_id=se.id AND i.status='completed'
 WHERE se.status IN ('available','in_progress','pending_grading','held','missed')
	 AND (t.status='missed' OR t.submitted_at IS NOT NULL OR i.outcome IN ('held','candidate_absent','interviewer_absent'))
	 ORDER BY (coalesce(t.status='missed',false) OR coalesce(i.outcome IN ('candidate_absent','interviewer_absent'),false)) DESC,se.id`)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	var result error
	for _, id := range ids {
		_, err := decideStages(ctx, pool, []string{id}, "", "", "", "", "")
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			result = errors.Join(result, err)
		}
	}
	return result
}

func (r *AssessmentRepository) DecideStages(ctx context.Context, ids []string, company, stage, decision, reason, expected string) ([]json.RawMessage, error) {
	if company == "" || (decision != "pass" && decision != "reject") {
		return nil, ErrDecisionConflict
	}
	return decideStages(ctx, r.pool, ids, company, stage, decision, reason, expected)
}

func decideStages(ctx context.Context, pool *pgxpool.Pool, ids []string, company, stage, decision, reason, expected string) ([]json.RawMessage, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	// Serialize decisions on the same application, including parallel stages.
	// Acquire locks in application order for bulk requests. NO KEY UPDATE is
	// compatible with foreign-key checks when the worker creates attempts.
	// Automatic sweeps defer busy applications instead of blocking unrelated
	// candidates. Manual decisions still wait for their application lock.
	lockClause := " FOR NO KEY UPDATE OF a"
	if decision == "" {
		lockClause += " SKIP LOCKED"
	}
	rows, err := tx.Query(ctx, `
 SELECT a.id::text FROM applications a JOIN pipeline_executions pe ON pe.application_id=a.id
 JOIN stage_executions se ON se.pipeline_execution_id=pe.id
 JOIN job_postings j ON j.id=a.posting_id
 WHERE se.id=ANY($1::text[]::uuid[]) AND ($2='' OR j.company_id::text=$2)
 ORDER BY a.id`+lockClause, ids, company)
	if err != nil {
		return nil, err
	}
	locked, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	lockedApplications := make(map[string]bool, len(locked))
	for _, application := range locked {
		lockedApplications[application] = true
	}
	if len(locked) == 0 && decision == "" {
		return nil, tx.Commit(ctx)
	}

	// A manual decision is never answered with a different outcome. If the stage
	// is already decided, or is decided automatically in this transaction, a
	// disagreeing request is a conflict instead of a silent success. Repeating
	// the same decision stays idempotent.
	requested := map[string]string{"pass": "passed", "reject": "rejected"}[decision]
	results := make([]json.RawMessage, 0, len(ids))
	for _, id := range ids {
		s, err := readAdvancement(ctx, tx, id, company, stage)
		if err != nil {
			return nil, err
		}
		if !lockedApplications[s.application] {
			continue
		}
		if s.active() {
			d := s.automaticDecision()
			actor := ""
			if decision != "" && (d.status == "passed" || d.status == "rejected") && d.status != requested {
				return nil, fmt.Errorf("%w: the recorded decision is %s", ErrDecisionConflict, decisionLabel(d.status))
			}
			if decision != "" && d.status != "passed" && d.status != "rejected" {
				if d.status != "held" || (expected != "" && expected != s.status && expected != d.status) {
					return nil, ErrDecisionConflict
				}
				d.kind, d.reason, actor = "manual", reason, company
				d.status = "rejected"
				if decision == "pass" {
					d.status = "passed"
				}
			}
			if err = applyAdvancement(ctx, tx, id, actor, s, d); err != nil {
				return nil, err
			}
		} else if decision != "" && s.status != requested {
			if s.status == "passed" || s.status == "rejected" {
				return nil, fmt.Errorf("%w: the recorded decision is %s", ErrDecisionConflict, decisionLabel(s.status))
			}
			return nil, ErrDecisionConflict
		}

		if decision != "" {
			var result json.RawMessage
			err = tx.QueryRow(ctx, `
    SELECT jsonb_build_object('id',id,'pipelineExecutionId',pipeline_execution_id,'stageId',stage_id,
     'status',status,'availableAt',available_at,'deadline',deadline,'startedAt',started_at,
     'completedAt',completed_at,'score',score,'decisionHistory',decision_history)
    FROM stage_executions WHERE id=$1::text::uuid`, id).Scan(&result)
			if err != nil {
				return nil, err
			}
			results = append(results, result)
		}
	}
	return results, tx.Commit(ctx)
}

func decisionLabel(status string) string {
	if status == "passed" {
		return "pass"
	}
	if status == "rejected" {
		return "rejection"
	}
	return status
}
