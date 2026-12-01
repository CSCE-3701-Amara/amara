package database

import (
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestHumanGradingQueueReturnsWholeCompanyAttempt(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `INSERT INTO candidates(id,name,email,password_hash,salt,created_at) VALUES(md5('hc')::uuid,'Candidate','human@example.test','','',now());
 INSERT INTO companies(id,email,password_hash,salt,legal_name) VALUES(md5('hco')::uuid,'human-co@example.test','','','Company');
 INSERT INTO interviewers(id,company_id,name,email,password_hash,salt,created_at,account_status) VALUES
 (md5('hreviewer')::uuid,md5('hco')::uuid,'Reviewer','reviewer@example.test','','',now(),'active'),
 (md5('hreviewer-other')::uuid,md5('hco')::uuid,'Other reviewer','reviewer-other@example.test','','',now(),'active');
 INSERT INTO job_postings(id,company_id,title) VALUES(md5('hj')::uuid,md5('hco')::uuid,'Role');
 INSERT INTO applications(id,posting_id,cand_id,status,screened_out) VALUES(md5('ha')::uuid,md5('hj')::uuid,md5('hc')::uuid,'admitted',false);
 INSERT INTO pipelines(id,posting_id) VALUES(md5('hp')::uuid,md5('hj')::uuid);
 INSERT INTO pipeline_versions(id,pipeline_id,version_number) VALUES(md5('hv')::uuid,md5('hp')::uuid,1);
 INSERT INTO pipeline_stages(id,version_id,name,module_type,stage_order,advancement_rule) VALUES(md5('hs')::uuid,md5('hv')::uuid,'English','assessment',1,'completion');
 INSERT INTO pipeline_executions(id,application_id,pipeline_version_id) VALUES(md5('hpe')::uuid,md5('ha')::uuid,md5('hv')::uuid);
 INSERT INTO stage_executions(id,pipeline_execution_id,stage_id,status) VALUES(md5('hse')::uuid,md5('hpe')::uuid,md5('hs')::uuid,'pending_grading');
 INSERT INTO assessment_instances(id,application_id,stage_id,status,deadline) VALUES(md5('hi')::uuid,md5('ha')::uuid,md5('hs')::uuid,'pending_grading',now()+interval '1 hour');
 INSERT INTO assessment_attempts(id,stage_execution_id,candidate_id,instance_id,status,started_at,deadline,submitted_at,selected_content,configuration_snapshot,saved_responses)
 VALUES(md5('ht')::uuid,md5('hse')::uuid,md5('hc')::uuid,md5('hi')::uuid,'pending_grading',now(),now()+interval '1 hour',now(),
 '[{"module_id":"m","questions":[{"prompt":"Explain","format":"long_text","points":10},{"prompt":"Describe","format":"short_text","points":5}]}]',
 '{"modules":[{"id":"m","configuration":{"definition":{"type":"english","threshold":50}}}]}',jsonb_build_object(md5(md5('ht')::uuid::text||':1:1')::uuid::text,'"A detailed answer"'::jsonb,md5(md5('ht')::uuid::text||':1:2')::uuid::text,'"A concise answer"'::jsonb));`)
	if err != nil {
		t.Fatal(err)
	}
	var company string
	if err := pool.QueryRow(ctx, `SELECT md5('hco')::uuid::text`).Scan(&company); err != nil {
		t.Fatal(err)
	}
	repo := NewAssessmentRepository(pool)
	page, err := repo.PendingHumanGrading(ctx, company, "", 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Data) != 2 || page.Pagination.Total != 1 || page.Pagination.Limit != 1 {
		t.Fatalf("page=%+v", page)
	}
	if page.Data[0].AttemptID != page.Data[1].AttemptID || page.Data[0].MaxPoints+page.Data[1].MaxPoints != 15 {
		t.Fatalf("incomplete attempt: %+v", page.Data)
	}
	var reviewer string
	if err := pool.QueryRow(ctx, `SELECT md5('hreviewer')::uuid::text`).Scan(&reviewer); err != nil {
		t.Fatal(err)
	}
	if err := repo.AssignHumanGrader(ctx, company, page.Data[0].AttemptID, reviewer); err != ErrAssessmentConflict {
		t.Fatalf("reviewer outside the stage could be assigned: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO assessment_stage_graders(stage_id,interviewer_id,assigned_by_company_id)
		VALUES(md5('hs')::uuid,$1::uuid,$2::uuid)`, reviewer, company); err != nil {
		t.Fatal(err)
	}
	if err := repo.AssignHumanGrader(ctx, company, page.Data[0].AttemptID, reviewer); err != nil {
		t.Fatal(err)
	}
	assigned, err := repo.PendingHumanGrading(ctx, company, reviewer, 10, 0)
	if err != nil || len(assigned.Data) != 2 || assigned.Data[0].ReviewerID == nil || *assigned.Data[0].ReviewerID != reviewer {
		t.Fatalf("assigned page=%+v err=%v", assigned, err)
	}
	var otherReviewer string
	if err := pool.QueryRow(ctx, `SELECT md5('hreviewer-other')::uuid::text`).Scan(&otherReviewer); err != nil {
		t.Fatal(err)
	}
	evidence := []QuestionEvidence{{QuestionID: page.Data[0].QuestionID, Score: intPtr(80)}, {QuestionID: page.Data[1].QuestionID, Score: intPtr(60)}}
	if err := repo.FinalizeAssignedEvidence(ctx, page.Data[0].AttemptID, company, otherReviewer, evidence); err != ErrAssessmentConflict {
		t.Fatalf("unassigned reviewer finalized attempt: %v", err)
	}
	if err := repo.UnassignHumanGrader(ctx, company, page.Data[0].AttemptID); err != nil {
		t.Fatal(err)
	}
	assigned, err = repo.PendingHumanGrading(ctx, company, reviewer, 10, 0)
	if err != nil || len(assigned.Data) != 0 || assigned.Pagination.Total != 0 {
		t.Fatalf("unassigned reviewer page=%+v err=%v", assigned, err)
	}
	if err := repo.AssignHumanGrader(ctx, company, page.Data[0].AttemptID, reviewer); err != nil {
		t.Fatal(err)
	}
	if err := repo.FinalizeAssignedEvidence(ctx, page.Data[0].AttemptID, company, reviewer, evidence); err != nil {
		t.Fatalf("assigned reviewer could not finalize attempt: %v", err)
	}
}

func intPtr(value int) *int { return &value }
