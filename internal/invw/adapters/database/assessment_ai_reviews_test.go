package database

import (
	"errors"
	"strings"
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/invw/ports"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func TestAssessmentAIReviewRequiresConsentAndStoresHumanReviewedDraft(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
		INSERT INTO candidates(id,name,email,password_hash,salt,created_at)
		VALUES(md5('ai-candidate')::uuid,'Candidate Name','ai-candidate@example.test','','',now());
		INSERT INTO companies(id,email,password_hash,salt,legal_name)
		VALUES(md5('ai-company')::uuid,'ai-company@example.test','','','Company');
		INSERT INTO job_postings(id,company_id,title)
		VALUES(md5('ai-posting')::uuid,md5('ai-company')::uuid,'Role');
		INSERT INTO applications(id,posting_id,cand_id,status,screened_out)
		VALUES(md5('ai-application')::uuid,md5('ai-posting')::uuid,md5('ai-candidate')::uuid,'admitted',false);
		INSERT INTO pipelines(id,posting_id) VALUES(md5('ai-pipeline')::uuid,md5('ai-posting')::uuid);
		INSERT INTO pipeline_versions(id,pipeline_id,version_number) VALUES(md5('ai-version')::uuid,md5('ai-pipeline')::uuid,1);
		INSERT INTO pipeline_stages(id,version_id,name,module_type,stage_order,advancement_rule)
		VALUES(md5('ai-stage')::uuid,md5('ai-version')::uuid,'Behavioral','assessment',1,'manual');
		INSERT INTO pipeline_executions(id,application_id,pipeline_version_id,status)
		VALUES(md5('ai-execution')::uuid,md5('ai-application')::uuid,md5('ai-version')::uuid,'active');
		INSERT INTO stage_executions(id,pipeline_execution_id,stage_id,status)
		VALUES(md5('ai-stage-execution')::uuid,md5('ai-execution')::uuid,md5('ai-stage')::uuid,'pending_grading');
		INSERT INTO assessment_instances(id,application_id,stage_id,status,deadline)
		VALUES(md5('ai-instance')::uuid,md5('ai-application')::uuid,md5('ai-stage')::uuid,'pending_grading',now()+interval '1 hour');
		INSERT INTO assessment_attempts(id,stage_execution_id,candidate_id,instance_id,status,started_at,deadline,submitted_at,selected_content,configuration_snapshot,saved_responses)
		VALUES(md5('ai-attempt')::uuid,md5('ai-stage-execution')::uuid,md5('ai-candidate')::uuid,md5('ai-instance')::uuid,'pending_grading',now(),now()+interval '1 hour',now(),
		'[ {"module_id":"module","questions":[{"prompt":"Explain a decision","format":"long_text","evaluation_criteria":["Clarity"]},{"prompt":"Implement a parser","format":"code","evaluation_criteria":["Correctness","Readable structure"],"test_cases":[{"input":"private input","expected_output":"private expected output","weight":1}]}]} ]',
		'{"modules":[]}',
		jsonb_build_object(md5(md5('ai-attempt')::uuid::text||':1:1')::uuid::text,'"I compared the options and explained the tradeoff."'::jsonb));`)
	if err != nil {
		t.Fatal(err)
	}
	repo := NewAssessmentRepository(pool)
	var attemptID, companyID string
	if err := pool.QueryRow(ctx, `SELECT md5('ai-attempt')::uuid::text, md5('ai-company')::uuid::text`).Scan(&attemptID, &companyID); err != nil {
		t.Fatal(err)
	}
	var questionID string
	if err := pool.QueryRow(ctx, `SELECT md5(md5('ai-attempt')::uuid::text||':1:1')::uuid::text`).Scan(&questionID); err != nil {
		t.Fatal(err)
	}
	var codeQuestionID string
	if err := pool.QueryRow(ctx, `SELECT md5(md5('ai-attempt')::uuid::text||':1:2')::uuid::text`).Scan(&codeQuestionID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE assessment_attempts SET saved_responses=saved_responses||jsonb_build_object($2::text,'{"language":"go","code":"func parse(input string) string { return input }"}'::jsonb) WHERE id=$1::uuid`, attemptID, codeQuestionID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.QueueAssessmentAIReview(ctx, attemptID, questionID, companyID, ""); !errors.Is(err, ErrAssessmentAIConsentRequired) {
		t.Fatalf("review without opt-in should be rejected, got %v", err)
	}
	// This fixture starts with a submitted attempt, so model the consent that
	// would already have been captured when the candidate started it.
	if _, err := pool.Exec(ctx, `UPDATE assessment_attempts
		SET ai_assistance_consent_at=statement_timestamp(), ai_assistance_consent_version=$2
		WHERE id=$1::uuid`, attemptID, "gemini-paid-demo-v1"); err != nil {
		t.Fatal(err)
	}
	job, err := repo.QueueAssessmentAIReview(ctx, attemptID, questionID, companyID, "")
	if err != nil || job.Status != "queued" {
		t.Fatalf("queue job=%+v err=%v", job, err)
	}
	source, claimed, err := repo.ClaimNextAssessmentAIReview(ctx)
	if err != nil || !claimed {
		t.Fatalf("claim source=%+v claimed=%t err=%v", source, claimed, err)
	}
	if source.Request.Question != "Explain a decision" || source.Request.Response == "" || strings.Contains(source.Request.Response, "Candidate Name") || strings.Contains(source.Request.Response, "ai-candidate@example.test") {
		t.Fatalf("AI prompt included unexpected identity data or omitted the answer: %+v", source.Request)
	}
	if err := repo.CompleteAssessmentAIReview(ctx, source, ports.ResponseReviewResult{
		Observations:           []ports.ResponseObservation{{Criterion: "Clarity", Evidence: "The tradeoff is named.", SuggestedFeedback: "State the alternatives more directly."}},
		CandidateFeedbackDraft: "You explain the tradeoff with a concrete example.",
	}); err != nil {
		t.Fatal(err)
	}
	completed, err := repo.AssessmentAIReviewsForAttempt(ctx, attemptID, companyID, "")
	if err != nil || len(completed) != 1 || completed[0].Status != "completed" {
		t.Fatalf("completed reviews=%+v err=%v", completed, err)
	}
	draft, err := repo.AssessmentAIFeedbackDraft(ctx, attemptID, companyID, "")
	if err != nil || draft.Draft != "You explain the tradeoff with a concrete example." {
		t.Fatalf("draft=%+v err=%v", draft, err)
	}
	if err := repo.SaveAssessmentAIFeedbackDraft(ctx, attemptID, companyID, "", "Human edited feedback."); err != nil {
		t.Fatal(err)
	}
	draft, err = repo.AssessmentAIFeedbackDraft(ctx, attemptID, companyID, "")
	if err != nil || draft.Draft != "Human edited feedback." {
		t.Fatalf("human-edited draft=%+v err=%v", draft, err)
	}
	// Code attempts are auto-scored before the stage is advanced to its held
	// state. AI review remains available then, while private test inputs and
	// expected outputs are represented only by aggregate pass counts.
	if _, err := pool.Exec(ctx, `UPDATE assessment_attempts SET status='scored',evaluated_at=now(),final_score=50,
		final_evidence=jsonb_build_array(jsonb_build_object('questionId',$2::text,'passedCases',1,'totalCases',1))
		WHERE id=$1::uuid`, attemptID, codeQuestionID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE pipeline_executions SET status='cancelled' WHERE id=md5('ai-execution')::uuid`); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.QueueAssessmentAIReview(ctx, attemptID, codeQuestionID, companyID, ""); !errors.Is(err, ErrAssessmentAIReviewNotReady) {
		t.Fatalf("cancelled pipeline should not accept AI review, got %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE pipeline_executions SET status='active' WHERE id=md5('ai-execution')::uuid`); err != nil {
		t.Fatal(err)
	}
	job, err = repo.QueueAssessmentAIReview(ctx, attemptID, codeQuestionID, companyID, "")
	if err != nil || job.Status != "queued" {
		t.Fatalf("queue completed coding response review: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE pipeline_executions SET status='cancelled' WHERE id=md5('ai-execution')::uuid`); err != nil {
		t.Fatal(err)
	}
	if _, claimed, err := repo.ClaimNextAssessmentAIReview(ctx); err != nil || claimed {
		t.Fatalf("canceled pipeline should not claim a queued AI review, claimed=%t err=%v", claimed, err)
	}
	queuedReviews, err := repo.AssessmentAIReviewsForAttempt(ctx, attemptID, companyID, "")
	if err != nil || len(queuedReviews) != 2 || queuedReviews[1].Status != "failed" || queuedReviews[1].LastErrorCode != "review_no_longer_eligible" {
		t.Fatalf("stale queued review was not closed cleanly: %+v err=%v", queuedReviews, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE pipeline_executions SET status='active' WHERE id=md5('ai-execution')::uuid`); err != nil {
		t.Fatal(err)
	}
	job, err = repo.QueueAssessmentAIReview(ctx, attemptID, codeQuestionID, companyID, "")
	if err != nil || job.Status != "queued" {
		t.Fatalf("eligible coding response review did not requeue after status recovery: %+v err=%v", job, err)
	}
	codeSource, claimed, err := repo.ClaimNextAssessmentAIReview(ctx)
	if err != nil || !claimed {
		t.Fatalf("claim coding review source=%+v claimed=%t err=%v", codeSource, claimed, err)
	}
	if !strings.Contains(codeSource.Request.Response, "func parse") || !strings.Contains(codeSource.Request.ExecutionEvidence, `"passedCases": 1`) ||
		strings.Contains(codeSource.Request.Response, "private expected output") || strings.Contains(codeSource.Request.ExecutionEvidence, "private input") {
		t.Fatalf("coding review included private test data or omitted aggregate evidence: %+v", codeSource.Request)
	}
	if err := repo.CompleteAssessmentAIReview(ctx, codeSource, ports.ResponseReviewResult{
		Observations:           []ports.ResponseObservation{{Criterion: "Correctness", Evidence: "The parser returns the input.", SuggestedFeedback: "Add malformed input handling."}},
		CandidateFeedbackDraft: "Add malformed input handling.",
	}); err != nil {
		t.Fatal(err)
	}
	draft, err = repo.AssessmentAIFeedbackDraft(ctx, attemptID, companyID, "")
	if err != nil || draft.Draft != "Human edited feedback." {
		t.Fatalf("coding review overwrote human-edited draft=%+v err=%v", draft, err)
	}
	completed, err = repo.AssessmentAIReviewsForAttempt(ctx, attemptID, companyID, "")
	if err != nil || len(completed) != 2 {
		t.Fatalf("expected completed text and code reviews, got %+v err=%v", completed, err)
	}
	if _, claimed, err := repo.ClaimNextAssessmentAIReview(ctx); err != nil || claimed {
		t.Fatalf("completed review should not be claimed again, claimed=%t err=%v", claimed, err)
	}
}
