package database

import (
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
	"testing"
)

func TestObjectiveGradingUsesPublishedAnswerKeysAndPointWeights(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `INSERT INTO candidates(id,name,email,password_hash,salt,created_at) VALUES(md5('oc')::uuid,'Candidate','objective@example.test','','',now());
 INSERT INTO companies(id,email,password_hash,salt,legal_name) VALUES(md5('oco')::uuid,'objective-co@example.test','','','Company');
 INSERT INTO job_postings(id,company_id,title) VALUES(md5('oj')::uuid,md5('oco')::uuid,'Role');
 INSERT INTO applications(id,posting_id,cand_id,status,screened_out) VALUES(md5('oa')::uuid,md5('oj')::uuid,md5('oc')::uuid,'admitted',false);
 INSERT INTO pipelines(id,posting_id) VALUES(md5('op')::uuid,md5('oj')::uuid);
 INSERT INTO pipeline_versions(id,pipeline_id,version_number) VALUES(md5('ov')::uuid,md5('op')::uuid,1);
 INSERT INTO pipeline_stages(id,version_id,name,module_type,stage_order,advancement_rule) VALUES(md5('os')::uuid,md5('ov')::uuid,'English','assessment',1,'completion');
 INSERT INTO pipeline_executions(id,application_id,pipeline_version_id) VALUES(md5('ope')::uuid,md5('oa')::uuid,md5('ov')::uuid);
 INSERT INTO stage_executions(id,pipeline_execution_id,stage_id,status) VALUES(md5('ose')::uuid,md5('ope')::uuid,md5('os')::uuid,'pending_grading');
 INSERT INTO assessment_instances(id,application_id,stage_id,status,deadline) VALUES(md5('oi')::uuid,md5('oa')::uuid,md5('os')::uuid,'pending_grading',now()+interval '1 hour');
 INSERT INTO assessment_attempts(id,stage_execution_id,candidate_id,instance_id,status,started_at,deadline,submitted_at,selected_content,configuration_snapshot,saved_responses)
 VALUES(md5('ot')::uuid,md5('ose')::uuid,md5('oc')::uuid,md5('oi')::uuid,'pending_grading',now(),now()+interval '1 hour',now(),
 '[{"module_id":"m","questions":[{"prompt":"Q1","format":"multiple_choice","options":["a","b"],"correct_options":[1],"points":3},{"prompt":"Q2","format":"multiple_choice","options":["a","b"],"correct_options":[0],"points":1}]}]',
 '{"modules":[{"id":"m","configuration":{"definition":{"type":"english","threshold":50}}}]}',
 jsonb_build_object(md5(md5('ot')::uuid::text||':1:1')::uuid::text,'[1]'::jsonb,md5(md5('ot')::uuid::text||':1:2')::uuid::text,'[1]'::jsonb));`)
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := NewAssessmentRepository(pool).GradeNextObjectiveAttempt(ctx)
	if err != nil || !claimed {
		t.Fatalf("claimed=%v err=%v", claimed, err)
	}
	var score int
	var status string
	if err := pool.QueryRow(ctx, `SELECT final_score,status FROM assessment_attempts`).Scan(&score, &status); err != nil || score != 75 || status != "scored" {
		t.Fatalf("score=%d status=%s err=%v", score, status, err)
	}
	claimed, err = NewAssessmentRepository(pool).GradeNextObjectiveAttempt(ctx)
	if err != nil || claimed {
		t.Fatalf("duplicate grading claimed=%v err=%v", claimed, err)
	}
}
