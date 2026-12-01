package database

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

type weightedRunner struct{ crash bool }

func (r weightedRunner) RunGradingCase(_ context.Context, _, _, input string) (domain.CodeGradingResult, error) {
	if input == "heavy" {
		return domain.CodeGradingResult{Output: "yes", Succeeded: true, RuntimeMs: new(int64(12)), PeakMemoryBytes: new(int64(1024))}, nil
	}
	if r.crash {
		return domain.CodeGradingResult{Output: "candidate controlled", RuntimeErrorStatus: 11, RuntimeMs: new(int64(98)), PeakMemoryBytes: new(int64(2048))}, nil
	}
	return domain.CodeGradingResult{TimedOut: true, RuntimeMs: new(int64(5000))}, nil
}
func TestCodeGradingPassRateAndLegacyWeightedRecoveryPostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `INSERT INTO candidates(id,name,email,password_hash,salt,created_at) VALUES(md5('c')::uuid,'C','c@example.test','','',now());
 INSERT INTO companies(id,email,password_hash,salt,legal_name) VALUES(md5('co')::uuid,'co@example.test','','','Company');
 INSERT INTO job_postings(id,company_id,title) VALUES(md5('j')::uuid,md5('co')::uuid,'Role');
 INSERT INTO applications(id,posting_id,cand_id,status,screened_out) VALUES(md5('a')::uuid,md5('j')::uuid,md5('c')::uuid,'admitted',false);
 INSERT INTO pipelines(id,posting_id) VALUES(md5('p')::uuid,md5('j')::uuid);
 INSERT INTO pipeline_versions(id,pipeline_id,version_number) VALUES(md5('v')::uuid,md5('p')::uuid,1);
 INSERT INTO pipeline_stages(id,version_id,name,module_type,stage_order,advancement_rule) VALUES(md5('s')::uuid,md5('v')::uuid,'Code','assessment',1,'completion');
 INSERT INTO pipeline_executions(id,application_id,pipeline_version_id) VALUES(md5('pe')::uuid,md5('a')::uuid,md5('v')::uuid);
 INSERT INTO stage_executions(id,pipeline_execution_id,stage_id,status) VALUES(md5('se')::uuid,md5('pe')::uuid,md5('s')::uuid,'pending_grading');
 INSERT INTO assessment_instances(id,application_id,stage_id,status,deadline) VALUES(md5('i')::uuid,md5('a')::uuid,md5('s')::uuid,'pending_grading',now()+interval '1 hour');
 INSERT INTO assessment_attempts(id,stage_execution_id,candidate_id,instance_id,status,started_at,deadline,submitted_at,selected_content,configuration_snapshot,saved_responses)
 VALUES(md5('t')::uuid,md5('se')::uuid,md5('c')::uuid,md5('i')::uuid,'pending_grading',now(),now()+interval '1 hour',now(),
 '[{"module_id":"m","questions":[{"prompt":"Code","format":"code","test_cases":[{"input":"heavy","expected_output":"yes","weight":9},{"input":"light","expected_output":"yes","weight":1}]}]}]',
 '{"modules":[{"id":"m","configuration":{"definition":{"type":"coding","threshold":80}}}]}',jsonb_build_object(md5(md5('t')::uuid::text||':1:1')::uuid::text,jsonb_build_object('language','python','code','print()')));`)
	if err != nil {
		t.Fatal(err)
	}
	repo := NewAssessmentRepository(pool)
	exec := func(query string) {
		t.Helper()
		if _, err := pool.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	for n := 0; n < 3; n++ {
		if n > 0 {
			_, err = pool.Exec(ctx, `UPDATE assessment_attempts SET final_score=NULL,final_evidence=jsonb_build_array(jsonb_build_object('questionId',md5(id::text||':1:1')::uuid::text,'passedCases',1,'totalCases',2)),code_grading_retry_at=NULL`)
			if err != nil {
				t.Fatal(err)
			}
		}
		claimed, err := repo.GradeNextCodeAttempt(ctx, weightedRunner{crash: n == 2})
		if err != nil || !claimed {
			t.Fatalf("grade: %v %v", claimed, err)
		}
		var score int
		var evidence json.RawMessage
		if err := pool.QueryRow(ctx, `SELECT final_score,final_evidence FROM assessment_attempts`).Scan(&score, &evidence); err != nil || score != 90 {
			t.Fatalf("score=%d evidence=%s error=%v", score, evidence, err)
		}
		var passed, total, passRate, failureCount int
		var caseNumber, sandboxStatus *int
		err = pool.QueryRow(ctx, `
            SELECT s.passed_cases, s.total_cases, s.pass_rate_score, jsonb_array_length(s.runtime_failures),
                (s.runtime_failures->0->>'caseNumber')::int, (s.runtime_failures->0->>'sandboxStatus')::int
            FROM ana_technical_scorecards s
            JOIN assessment_attempts a ON a.id = s.attempt_id AND a.candidate_id = md5('c')::uuid
        `).Scan(&passed, &total, &passRate, &failureCount, &caseNumber, &sandboxStatus)
		if err != nil || passed != 1 || total != 2 {
			t.Fatalf("scorecard counts = %d/%d, error = %v", passed, total, err)
		}
		if n < 2 && (passRate != 50 || failureCount != 0) {
			t.Fatalf("no-crash scorecard: pass rate = %d, failures = %d", passRate, failureCount)
		}
		if n == 2 && (passRate != 0 || failureCount != 1 || caseNumber == nil || *caseNumber != 2 ||
			sandboxStatus == nil || *sandboxStatus != 11) {
			t.Fatalf("crash scorecard: pass rate = %d, failures = %d, case = %v, status = %v",
				passRate, failureCount, caseNumber, sandboxStatus)
		}
		var runtime, memory int64
		var caseTimedOut bool
		var estimate string
		err = pool.QueryRow(ctx, `
            SELECT slowest_runtime_ms, peak_memory_bytes,
                coalesce((questions->0->'cases'->1->>'timedOut')::bool, false),
                questions->0->>'complexityEstimate'
            FROM ana_assessment_execution_metrics
        `).Scan(&runtime, &memory, &caseTimedOut, &estimate)
		wantRuntime, wantMemory := int64(5000), int64(1024)
		if n == 2 {
			wantRuntime, wantMemory = 98, 2048
		}
		if err != nil || runtime != wantRuntime || memory != wantMemory || caseTimedOut != (n != 2) || estimate != "O(1)" {
			t.Fatalf("metrics runtime %d memory %d timeout %v estimate %s error %v",
				runtime, memory, caseTimedOut, estimate, err)
		}
		if claimed, err := repo.GradeNextCodeAttempt(ctx, weightedRunner{}); claimed || err != nil {
			t.Fatalf("repeat grading: %v %v", claimed, err)
		}
	}
	exec(`UPDATE assessment_attempts
		SET status='pending_grading',
			configuration_snapshot='{"modules":[{"id":"m","configuration":{"definition":{"type":"coding","minimum_tests_passed":1}}}]}',
			final_score=NULL, final_evidence=NULL, evaluated_at=NULL, code_grading_retry_at=NULL
		WHERE id=md5('t')::uuid`)
	if claimed, err := repo.GradeNextCodeAttempt(ctx, weightedRunner{}); !claimed || err != nil {
		t.Fatalf("grade pass rate: %v %v", claimed, err)
	}
	var score int
	var evidence json.RawMessage
	if err := pool.QueryRow(ctx, `SELECT final_score,final_evidence FROM assessment_attempts`).Scan(&score, &evidence); err != nil || score != 50 {
		t.Fatalf("pass-rate score=%d evidence=%s error=%v", score, evidence, err)
	}
	var scoredEvidence []QuestionEvidence
	if err := json.Unmarshal(evidence, &scoredEvidence); err != nil || len(scoredEvidence) != 1 ||
		scoredEvidence[0].PassedCases == nil || *scoredEvidence[0].PassedCases != 1 ||
		scoredEvidence[0].TotalCases == nil || *scoredEvidence[0].TotalCases != 2 ||
		scoredEvidence[0].Score == nil || *scoredEvidence[0].Score != 50 {
		t.Fatalf("unexpected pass-rate evidence: %s (%v)", evidence, err)
	}
	exec(`UPDATE assessment_attempts
		SET status='pending_grading',
			configuration_snapshot='{"modules":[{"id":"m","configuration":{"definition":{"type":"coding","threshold":80}}}]}',
			final_score=NULL, final_evidence=NULL, evaluated_at=NULL, code_grading_retry_at=NULL
		WHERE id=md5('t')::uuid`)
	if claimed, err := repo.GradeNextCodeAttempt(ctx, weightedRunner{}); !claimed || err != nil {
		t.Fatalf("restore legacy weighted grading: %v %v", claimed, err)
	}
	if err := pool.QueryRow(ctx, `SELECT final_score FROM assessment_attempts`).Scan(&score); err != nil || score != 90 {
		t.Fatalf("legacy weighted score=%d error=%v", score, err)
	}
	if err := ReconcileAdvancement(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM stage_executions`).Scan(&status); err != nil || status != "passed" {
		t.Fatalf("advancement=%s error=%v", status, err)
	}
}
