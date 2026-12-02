-- +goose Up
ALTER TABLE assessment_results
    ALTER COLUMN passed DROP NOT NULL;

INSERT INTO assessment_results (
    id, instance_id, passed, score, is_disclosed, attempt_id, scored_at
)
SELECT gen_random_uuid(), i.id,
       CASE WHEN se.status = 'passed' THEN true
            WHEN se.status = 'rejected' THEN false END,
       t.final_score, false, t.id, t.evaluated_at
FROM assessment_attempts t
JOIN assessment_instances i ON i.id = t.instance_id
JOIN stage_executions se ON se.id = t.stage_execution_id
WHERE t.status = 'scored' AND t.evaluated_at IS NOT NULL
  AND se.status IN ('passed', 'rejected', 'held', 'pending_grading')
ON CONFLICT (instance_id) DO NOTHING;
