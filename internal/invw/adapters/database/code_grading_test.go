package database

import (
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestNormalizeCodeOutputHandlesJSONFormattingAndPlainText(t *testing.T) {
	tests := []struct {
		name, input, want string
	}{
		{name: "compact array", input: " [1, 2, 3]\r\n", want: "[1,2,3]"},
		{name: "object key order", input: "{\"z\":2, \"a\":1}", want: "{\"a\":1,\"z\":2}"},
		{name: "plain text trailing newline", input: "a3b2c\r\n", want: "a3b2c"},
		{name: "empty output", input: "\n", want: ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := normalizeCodeOutput(test.input); got != test.want {
				t.Fatalf("normalizeCodeOutput(%q) = %q, want %q", test.input, got, test.want)
			}
		})
	}
}

func TestSaveAssignedMixedEvidencePreservesBehavioralAndScoredReviews(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `INSERT INTO candidates(id,name,email,password_hash,salt,created_at) VALUES(md5('mc')::uuid,'Candidate','mixed@example.test','','',now());
 INSERT INTO companies(id,email,password_hash,salt,legal_name) VALUES(md5('mco')::uuid,'mixed-co@example.test','','','Company');
 INSERT INTO interviewers(id,company_id,name,email,password_hash,salt,created_at,account_status) VALUES(md5('mr')::uuid,md5('mco')::uuid,'Reviewer','mixed-reviewer@example.test','','',now(),'active');
 INSERT INTO job_postings(id,company_id,title) VALUES(md5('mj')::uuid,md5('mco')::uuid,'Role');
 INSERT INTO applications(id,posting_id,cand_id,status,screened_out) VALUES(md5('ma')::uuid,md5('mj')::uuid,md5('mc')::uuid,'admitted',false);
 INSERT INTO pipelines(id,posting_id) VALUES(md5('mp')::uuid,md5('mj')::uuid);
 INSERT INTO pipeline_versions(id,pipeline_id,version_number) VALUES(md5('mv')::uuid,md5('mp')::uuid,1);
 INSERT INTO pipeline_stages(id,version_id,name,module_type,stage_order,advancement_rule) VALUES(md5('ms')::uuid,md5('mv')::uuid,'Mixed assessment','assessment',1,'completion');
 INSERT INTO pipeline_executions(id,application_id,pipeline_version_id) VALUES(md5('mpe')::uuid,md5('ma')::uuid,md5('mv')::uuid);
 INSERT INTO stage_executions(id,pipeline_execution_id,stage_id,status) VALUES(md5('mse')::uuid,md5('mpe')::uuid,md5('ms')::uuid,'pending_grading');
 INSERT INTO assessment_instances(id,application_id,stage_id,status,deadline) VALUES(md5('mi')::uuid,md5('ma')::uuid,md5('ms')::uuid,'pending_grading',now()+interval '1 hour');
 INSERT INTO assessment_attempts(id,stage_execution_id,candidate_id,instance_id,status,started_at,deadline,submitted_at,selected_content,configuration_snapshot)
 VALUES(md5('mt')::uuid,md5('mse')::uuid,md5('mc')::uuid,md5('mi')::uuid,'pending_grading',now(),now()+interval '1 hour',now(),
 '[{"module_id":"code","questions":[{"prompt":"Print one","format":"code","test_cases":[{"input":"","expected_output":"1","weight":1}]}]},{"module_id":"behavioral","questions":[{"prompt":"Describe an example","format":"long_text"}]},{"module_id":"english","questions":[{"prompt":"Explain the choice","format":"long_text","points":10}]}]',
 '{"modules":[{"id":"code","configuration":{"definition":{"type":"coding","threshold":50}}},{"id":"behavioral","configuration":{"definition":{"type":"behavioral"}}},{"id":"english","configuration":{"definition":{"type":"english","threshold":50}}}]}');
 INSERT INTO assessment_review_assignments(attempt_id,company_id,interviewer_id,assigned_by_company_id) VALUES(md5('mt')::uuid,md5('mco')::uuid,md5('mr')::uuid,md5('mco')::uuid);`)
	if err != nil {
		t.Fatal(err)
	}
	var company, reviewer, attempt, behavioralID, scoredID string
	if err := pool.QueryRow(ctx, `SELECT md5('mco')::uuid::text,md5('mr')::uuid::text,md5('mt')::uuid::text,md5(md5('mt')::uuid::text||':2:1')::uuid::text,md5(md5('mt')::uuid::text||':3:1')::uuid::text`).Scan(&company, &reviewer, &attempt, &behavioralID, &scoredID); err != nil {
		t.Fatal(err)
	}
	valid := []QuestionEvidence{{QuestionID: behavioralID, Notes: "The candidate described a clear contribution."}, {QuestionID: scoredID, Score: intPtr(80)}}
	missingObservation := []QuestionEvidence{{QuestionID: behavioralID}, {QuestionID: scoredID, Score: intPtr(80)}}
	repo := NewAssessmentRepository(pool)
	if err := repo.SaveAssignedMixedEvidence(ctx, attempt, company, reviewer, missingObservation); err != ErrAssessmentConflict {
		t.Fatalf("behavioral evidence without reviewer observations should fail, got %v", err)
	}
	if err := repo.SaveAssignedMixedEvidence(ctx, attempt, company, "00000000-0000-4000-8000-000000000001", valid); err != ErrAssessmentConflict {
		t.Fatalf("unassigned reviewer should not save evidence, got %v", err)
	}
	if err := repo.SaveAssignedMixedEvidence(ctx, attempt, company, reviewer, valid); err != nil {
		t.Fatalf("valid mixed evidence was rejected: %v", err)
	}
	var saved []QuestionEvidence
	if err := pool.QueryRow(ctx, `SELECT non_code_evidence FROM assessment_attempts WHERE id=md5('mt')::uuid`).Scan(&saved); err != nil {
		t.Fatal(err)
	}
	if len(saved) != 2 || saved[0].Score != nil || saved[0].Notes == "" || saved[1].Score == nil || *saved[1].Score != 80 {
		t.Fatalf("saved mixed evidence lost scoring modes: %+v", saved)
	}
	page, err := repo.PendingHumanGrading(ctx, company, reviewer, 10, 0)
	if err != nil || len(page.Data) != 0 {
		t.Fatalf("reviewed mixed attempt remained in the queue: %+v err=%v", page, err)
	}
}
