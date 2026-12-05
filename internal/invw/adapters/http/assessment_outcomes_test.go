package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	authdomain "github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	authports "github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
	"github.com/CSCE-3701-Amara/amara/internal/invw/adapters/judge0"
	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

type outcomeSessions struct{}

func (outcomeSessions) ValidateSession(_ context.Context, token string) (authports.Identity, error) {
	switch token {
	case "candidate":
		return authports.Identity{AccountType: authdomain.AccountTypeCandidate, AccountID: "00000000-0000-0000-0000-000000000001"}, nil
	case "other-candidate":
		return authports.Identity{AccountType: authdomain.AccountTypeCandidate, AccountID: "00000000-0000-0000-0000-000000000099"}, nil
	case "company":
		return authports.Identity{AccountType: authdomain.AccountTypeCompany, CompanyID: "00000000-0000-0000-0000-000000000002"}, nil
	case "orphan-company":
		return authports.Identity{AccountType: authdomain.AccountTypeCompany, AccountID: "00000000-0000-0000-0000-000000000098"}, nil
	case "other-company":
		return authports.Identity{AccountType: authdomain.AccountTypeCompany, CompanyID: "00000000-0000-0000-0000-000000000098"}, nil
	case "interviewer":
		return authports.Identity{AccountType: authdomain.AccountTypeInterviewer, AccountID: "00000000-0000-0000-0000-000000000040", CompanyID: "00000000-0000-0000-0000-000000000002"}, nil
	case "other-interviewer":
		return authports.Identity{AccountType: authdomain.AccountTypeInterviewer, AccountID: "00000000-0000-0000-0000-000000000041", CompanyID: "00000000-0000-0000-0000-000000000002"}, nil
	default:
		return authports.Identity{}, authdomain.ErrInvalidSession
	}
}

func TestAssessmentOutcomePathsPostgres(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	pool := testutil.Postgres(t)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`
		INSERT INTO candidates (id, name, email, password_hash, salt, created_at)
		VALUES ('00000000-0000-0000-0000-000000000001', 'Candidate', 'candidate@example.test', '', '', now());
		INSERT INTO companies (id, email, password_hash, salt, legal_name)
		VALUES ('00000000-0000-0000-0000-000000000002', 'company@example.test', '', '', 'Company');
		INSERT INTO job_postings (id, company_id, title)
		VALUES ('00000000-0000-0000-0000-000000000003', '00000000-0000-0000-0000-000000000002', 'Role');
		INSERT INTO applications (id, posting_id, cand_id, status, submitted_at, screened_out)
		VALUES ('00000000-0000-0000-0000-000000000004', '00000000-0000-0000-0000-000000000003',
			'00000000-0000-0000-0000-000000000001', 'admitted', now(), false);
		INSERT INTO pipelines (id, posting_id)
		VALUES ('00000000-0000-0000-0000-000000000005', '00000000-0000-0000-0000-000000000003');
		INSERT INTO pipeline_versions (id, pipeline_id, version_number, is_published)
		VALUES ('00000000-0000-0000-0000-000000000006', '00000000-0000-0000-0000-000000000005', 1, true);
		UPDATE pipelines SET published_version_id = '00000000-0000-0000-0000-000000000006';
		INSERT INTO pipeline_stages (id, version_id, name, module_type, stage_order, scheduled_start_at, scheduled_end_at)
		SELECT ('00000000-0000-0000-0000-00000000001' || n)::uuid, '00000000-0000-0000-0000-000000000006',
			'Stage ' || n, 'assessment', n, now() - interval '2 hours',
			now() + CASE WHEN n = 1 THEN interval '-1 hour' ELSE interval '1 hour' END
		FROM generate_series(1, 5) n;
		UPDATE pipeline_stages SET advancement_rule='completion' WHERE stage_order=3;
		INSERT INTO modules (id, name, type, published)
		VALUES ('00000000-0000-0000-0000-000000000020', 'Module', 'behavioral', true);
		INSERT INTO test_configurations (id, stage_id, test_module_id, configuration)
		SELECT gen_random_uuid(), id, '00000000-0000-0000-0000-000000000020',
			jsonb_build_object('definition', CASE stage_order
				WHEN 3 THEN '{"type":"coding","minimum_tests_passed":1,"questions":[{"prompt":"Code","format":"code","sample_input":"public input","sample_output":"public output","minimum_cases_passed":1,"test_cases":[{"input":"secret"}]},{"prompt":"Code again","format":"code","minimum_cases_passed":1,"test_cases":[{"input":"secret"}]}]}'::jsonb
				WHEN 4 THEN '{"type":"recorded_video","behavioral":true,"questions":[{"prompt":"Video","format":"video"}]}'::jsonb
				WHEN 5 THEN '{"type":"recorded_video","questions":[{"prompt":"Video","format":"video"}]}'::jsonb
				ELSE '{"type":"behavioral","questions":[{"prompt":"Describe","format":"long_text"}]}'::jsonb END)
		FROM pipeline_stages;
		UPDATE test_configurations SET configuration = jsonb_set(configuration, '{definition,amarat}',
			'[{"name":"Communication","description":"Behavioral assessment award"}]')
		WHERE stage_id = '00000000-0000-0000-0000-000000000012';
		INSERT INTO pipeline_stages (id, version_id, name, module_type, stage_order,
			scheduled_start_at, scheduled_end_at, interview_configuration)
		VALUES ('00000000-0000-0000-0000-000000000016', '00000000-0000-0000-0000-000000000006',
			'Interview', 'live_interview', 6, now() - interval '2 hours', now() - interval '1 hour',
			'{"behavioral":true}'),
			('00000000-0000-0000-0000-000000000017', '00000000-0000-0000-0000-000000000006',
			'Scored interview', 'live_interview', 7, now() - interval '2 hours', now() - interval '1 hour', '{}');
	`)
	sweep := func() {
		t.Helper()
		if err := database.SpawnAssessmentInstances(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	sweep()
	exec(`
		INSERT INTO stage_executions (id, pipeline_execution_id, stage_id, status, available_at, deadline)
		SELECT gen_random_uuid(), pe.id, s.id, 'available', now(), s.scheduled_end_at
		FROM pipeline_executions pe JOIN pipeline_stages s ON s.version_id = pe.pipeline_version_id
		WHERE s.stage_order > 1
	`)
	sweep()
	sweep()
	exec(`
		INSERT INTO interviews (id, stage_execution_id, scheduled_start_at, scheduled_end_at, status, rubric_snapshot)
		SELECT ('00000000-0000-0000-0000-00000000003' || (s.stage_order - 6))::uuid, se.id,
			now() - interval '90 minutes', now() - interval '60 minutes', 'confirmed', '[{"id":"criterion"}]'
		FROM stage_executions se JOIN pipeline_stages s ON s.id = se.stage_id WHERE s.stage_order IN (6, 7);
		INSERT INTO interviewers (id, company_id, name, email, password_hash, salt, created_at, account_status)
		VALUES ('00000000-0000-0000-0000-000000000040', '00000000-0000-0000-0000-000000000002',
			'Interviewer', 'interviewer@example.test', '', '', now(), 'active'),
			('00000000-0000-0000-0000-000000000041', '00000000-0000-0000-0000-000000000002',
			'Other interviewer', 'other-interviewer@example.test', '', '', now(), 'active');
		INSERT INTO interviewer_assignments (interview_id, interviewer_id, scorecard_status)
		SELECT id, '00000000-0000-0000-0000-000000000040', 'submitted' FROM interviews;
		INSERT INTO interview_feedback (id, interview_id, interviewer_id, ratings, recommendation, submitted_at)
		SELECT gen_random_uuid(), interview_id, interviewer_id, '{"criterion":4}', 'Recommend', now()
		FROM interviewer_assignments;
	`)

	repo := database.NewAssessmentRepository(pool)
	router := gin.New()
	handler := NewAssessmentHandler(repo, outcomeSessions{})
	handler.RegisterRoutes(router.Group("/v1"))
	NewPipelineHandler(nil, outcomeSessions{}).RegisterRoutes(router.Group("/v1"))
	request := func(method, path, token, body string, status int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, "/v1"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "amara_session", Value: token})
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != status {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, res.Code, status, res.Body)
		}
		return res.Body.Bytes()
	}
	load := func(stage int) (id, instance, status string, auto bool) {
		t.Helper()
		err := pool.QueryRow(ctx, `
			SELECT a.id::text, a.instance_id::text, a.status, a.auto_submitted
			FROM assessment_attempts a JOIN stage_executions se ON se.id = a.stage_execution_id
			JOIN pipeline_stages s ON s.id = se.stage_id WHERE s.stage_order = $1
		`, stage).Scan(&id, &instance, &status, &auto)
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	assertStage := func(stage int, wantStatus string, wantScore *int) {
		t.Helper()
		var matches bool
		err := pool.QueryRow(ctx, `
			SELECT se.status = $2 AND se.started_at IS NOT DISTINCT FROM a.started_at
				AND se.deadline IS NOT DISTINCT FROM a.deadline
				AND se.completed_at IS NOT DISTINCT FROM
					CASE WHEN a.status = 'missed' THEN a.deadline ELSE a.submitted_at END
				AND se.score IS NOT DISTINCT FROM $3::int
			FROM assessment_attempts a JOIN stage_executions se ON se.id = a.stage_execution_id
			JOIN pipeline_stages s ON s.id = se.stage_id WHERE s.stage_order = $1
		`, stage, wantStatus, wantScore).Scan(&matches)
		if err != nil || !matches {
			t.Fatalf("stage %d did not mirror the attempt as %s with score %v: %v", stage, wantStatus, wantScore, err)
		}
	}
	assertStage(1, "missed", nil)
	_, _, status, auto := load(1)
	if status != "missed" || auto {
		t.Fatalf("unspawned expiry: %s, auto=%v", status, auto)
	}
	start := func(stage int) (path, id, question string) {
		t.Helper()
		id, instance, _, _ := load(stage)
		raw := request(http.MethodPost, "/assessment-instances/"+instance+"/start", "candidate", "", http.StatusOK)
		var response struct {
			Questions []struct{ ID string }
		}
		if err := json.Unmarshal(raw, &response); err != nil || len(response.Questions) == 0 || strings.Contains(string(raw), "secret") {
			t.Fatalf("unsafe or invalid candidate content: %s (%v)", raw, err)
		}
		assertStage(stage, "in_progress", nil)
		return "/assessment-attempts/" + id, id, response.Questions[0].ID
	}
	for _, stage := range []int{2, 4, 5} {
		path, id, question := start(stage)
		if stage == 4 {
			exec(`INSERT INTO assessment_review_assignments(attempt_id,company_id,interviewer_id,assigned_by_company_id)
				VALUES($1::uuid,'00000000-0000-0000-0000-000000000002','00000000-0000-0000-0000-000000000040','00000000-0000-0000-0000-000000000002')`, id)

			content := bytes.Repeat([]byte("recording"), (11<<20)/9)
			upload := func(data []byte, size int) *httptest.ResponseRecorder {
				t.Helper()
				req := httptest.NewRequest(http.MethodPut, "/v1"+path+"/recordings/"+question, bytes.NewReader(data))
				req.Header.Set("Content-Type", "video/webm")
				req.Header.Set("X-Recording-Size", strconv.Itoa(size))
				req.AddCookie(&http.Cookie{Name: "amara_session", Value: "candidate"})
				res := httptest.NewRecorder()
				router.ServeHTTP(res, req)
				return res
			}
			res := upload(content, len(content))
			if res.Code != http.StatusOK {
				t.Fatalf("upload: %d %s", res.Code, res.Body.String())
			}
			var result struct {
				VideoURL string `json:"videoUrl"`
			}
			if err := json.Unmarshal(res.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if res := upload([]byte("partial"), 100); res.Code != http.StatusBadRequest {
				t.Fatalf("partial upload: %d", res.Code)
			}
			oversized := bytes.Repeat([]byte("x"), (25<<20)+1)
			if res := upload(oversized, len(oversized)); res.Code != http.StatusBadRequest {
				t.Fatalf("oversized upload: %d", res.Code)
			}
			req := httptest.NewRequest(http.MethodGet, result.VideoURL, nil)
			req.AddCookie(&http.Cookie{Name: "amara_session", Value: "candidate"})
			download := httptest.NewRecorder()
			router.ServeHTTP(download, req)
			if download.Code != http.StatusOK || !bytes.Equal(download.Body.Bytes(), content) {
				t.Fatalf("recording changed after partial upload: %d", download.Code)
			}
			req = httptest.NewRequest(http.MethodGet, result.VideoURL, nil)
			req.AddCookie(&http.Cookie{Name: "amara_session", Value: "other-candidate"})
			download = httptest.NewRecorder()
			router.ServeHTTP(download, req)
			if download.Code != http.StatusNotFound {
				t.Fatalf("recording leaked: %d", download.Code)
			}
			for _, reviewer := range []struct {
				token string
				want  int
			}{{"interviewer", http.StatusOK}, {"other-interviewer", http.StatusNotFound}} {
				req := httptest.NewRequest(http.MethodGet, result.VideoURL, nil)
				req.AddCookie(&http.Cookie{Name: "amara_session", Value: reviewer.token})
				download := httptest.NewRecorder()
				router.ServeHTTP(download, req)
				if download.Code != reviewer.want {
					t.Fatalf("recording access for %s: got %d want %d", reviewer.token, download.Code, reviewer.want)
				}
			}
		}
		answer := `{"response":"example"}`
		if stage != 2 {
			answer = `{"response":{"videoUrl":"https://example.test/recording"}}`
		}
		request(http.MethodPut, path+"/submissions/"+question, "candidate", answer, http.StatusOK)
		first := request(http.MethodPost, path+"/submission", "candidate", "", http.StatusOK)
		_, _, submittedStatus, wasAutomatic := load(stage)
		wantStatus := "submitted"
		if stage == 5 {
			wantStatus = "pending_grading"
		}
		if submittedStatus != wantStatus || wasAutomatic {
			t.Fatalf("stage %d submitted with status=%s, automatic=%v", stage, submittedStatus, wasAutomatic)
		}
		stageStatus := "held"
		if wantStatus == "pending_grading" {
			stageStatus = "pending_grading"
		}
		assertStage(stage, stageStatus, nil)
		retry := request(http.MethodPost, path+"/submission", "candidate", "", http.StatusOK)
		if string(first) != string(retry) {
			t.Fatalf("submission retry changed attempt: %s vs %s", first, retry)
		}
		evidence := fmt.Sprintf(`{"evidence":[{"questionId":%q,"notes":"reviewed"}]}`, question)
		if stage == 5 {
			evidence = fmt.Sprintf(`{"evidence":[{"questionId":%q,"score":80}]}`, question)
		}
		request(http.MethodPost, path+"/evaluation", "orphan-company", evidence, http.StatusForbidden)
		grader := "company"
		if stage == 4 {
			request(http.MethodPost, path+"/evaluation", "company", evidence, http.StatusConflict)
			grader = "interviewer"
		}
		request(http.MethodPost, path+"/evaluation", grader, evidence, http.StatusNoContent)
		request(http.MethodPost, path+"/evaluation", grader, evidence, http.StatusNoContent)
		review := request(http.MethodGet, path+"/evaluation", "company", "", http.StatusOK)
		var score *int
		want := `"finalScore":null`
		if stage == 5 {
			value := 80
			score = &value
			want = `"finalScore":80`
		}
		assertStage(stage, "held", score)
		if !strings.Contains(string(review), want) {
			t.Fatalf("unexpected review: %s", review)
		}
	}
	codingPath, id, question := start(3)
	candidateView := string(request(http.MethodGet, codingPath, "candidate", "", http.StatusOK))
	if !strings.Contains(candidateView, `"sampleInput":"public input"`) ||
		!strings.Contains(candidateView, `"sampleOutput":"public output"`) ||
		strings.Contains(candidateView, "secret") || strings.Contains(candidateView, "test_cases") {
		t.Fatalf("candidate view must expose only public example data: %s", candidateView)
	}
	runBody := fmt.Sprintf(`{"questionId":%q,"language":"python","source":"print(input())","stdin":"hello"}`, question)
	request(http.MethodPost, codingPath+"/run", "company", runBody, http.StatusForbidden)
	request(http.MethodPost, codingPath+"/run", "candidate", runBody, http.StatusServiceUnavailable)
	handler.ConfigureRunner(codeRunStub{})
	request(http.MethodPost, codingPath+"/run", "other-candidate", runBody, http.StatusNotFound)
	request(http.MethodPost, codingPath+"/run", "candidate", fmt.Sprintf(`{"language":"python","source":%q}`, strings.Repeat("x", 65537)), http.StatusBadRequest)
	handler.runs <- struct{}{}
	handler.runs <- struct{}{}
	request(http.MethodPost, codingPath+"/run", "candidate", runBody, http.StatusTooManyRequests)
	<-handler.runs
	<-handler.runs
	runResult := request(http.MethodPost, codingPath+"/run", "candidate", runBody, http.StatusOK)
	if !strings.Contains(string(runResult), `"stdout":"hello"`) || !strings.Contains(string(runResult), `"runtimeMs":17`) {
		t.Fatalf("execution output: %s", runResult)
	}
	request(http.MethodPost, codingPath+"/run", "candidate", strings.Replace(runBody, question, "00000000-0000-0000-0000-000000000099", 1), http.StatusNotFound)
	handler.ConfigureRunner(codeRunStub{fail: true})
	request(http.MethodPost, codingPath+"/run", "candidate", runBody, http.StatusServiceUnavailable)
	handler.ConfigureRunner(codeRunStub{})

	request(http.MethodPut, codingPath+"/submissions/"+question, "candidate",
		`{"response":{"language":"python","code":"print()"}}`, http.StatusOK)
	reloaded := request(http.MethodGet, codingPath, "candidate", "", http.StatusOK)
	var restored struct {
		SavedResponses map[string]struct {
			Language string
			Code     string
		} `json:"savedResponses"`
	}
	if err := json.Unmarshal(reloaded, &restored); err != nil || restored.SavedResponses[question].Language != "python" || restored.SavedResponses[question].Code != "print()" {
		t.Fatalf("saved code not restored: %s (%v)", reloaded, err)
	}
	request(http.MethodGet, codingPath, "company", "", http.StatusForbidden)

	exec("UPDATE assessment_attempts SET deadline = now() - interval '1 second' WHERE id = $1::uuid", id)
	request(http.MethodPost, codingPath+"/run", "candidate", runBody, http.StatusConflict)
	sweep()
	_, _, status, auto = load(3)
	if status != "pending_grading" || !auto {
		t.Fatalf("started expiry: %s, auto=%v", status, auto)
	}
	assertStage(3, "pending_grading", nil)
	passed, total := 2, 1
	evidence := []database.QuestionEvidence{{QuestionID: question, PassedCases: &passed, TotalCases: &total}}
	if err := repo.FinalizeEvidence(ctx, id, "", evidence); err != database.ErrAssessmentConflict {
		t.Fatalf("invalid evaluator evidence: %v", err)
	}
	_, _, status, _ = load(3)
	if status != "pending_grading" {
		t.Fatalf("invalid evidence changed status to %s", status)
	}

	exec(`UPDATE stage_executions SET status='locked' WHERE stage_id IN (
		SELECT id FROM pipeline_stages WHERE stage_order=1)`)
	if err := database.ReconcileAdvancement(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var codingStageStatus string
	if err := pool.QueryRow(ctx, `SELECT se.status FROM stage_executions se JOIN assessment_attempts a
		ON a.stage_execution_id=se.id WHERE a.id=$1::uuid`, id).Scan(&codingStageStatus); err != nil || codingStageStatus != "pending_grading" {
		t.Fatalf("pending coding outcome advanced: %s (%v)", codingStageStatus, err)
	}
	var secondQuestion string
	if err := pool.QueryRow(ctx, `SELECT md5($1::text||':1:2')::uuid::text`, id).Scan(&secondQuestion); err != nil {
		t.Fatal(err)
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/unavailable/") {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		switch r.Method {
		case http.MethodPost:
			fmt.Fprint(w, `{"token":"test-run"}`)
		case http.MethodGet:
			fmt.Fprint(w, `{"status":{"id":3},"stdout":"Cg=="}`)
		}
	}))
	defer provider.Close()
	unavailable, err := judge0.New(provider.URL+"/unavailable", "", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if claimed, err := repo.GradeNextCodeAttempt(ctx, unavailable); !claimed || err == nil {
		t.Fatalf("grade during provider outage: claimed=%v: %v", claimed, err)
	}
	runner, err := judge0.New(provider.URL, "", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if claimed, err := repo.GradeNextCodeAttempt(ctx, runner); claimed || err != nil {
		t.Fatalf("grading retried before backoff elapsed: claimed=%v: %v", claimed, err)
	}
	exec("UPDATE assessment_attempts SET code_grading_retry_at = now() WHERE id = $1::uuid", id)
	exec(`UPDATE assessment_attempts
		SET selected_content = jsonb_set(selected_content, '{0,questions,1,format}', '"short_text"')
		WHERE id = $1::uuid`, id)
	if claimed, err := repo.GradeNextCodeAttempt(ctx, runner); claimed || err != nil {
		t.Fatalf("automatic grading claimed an attempt requiring separate scores: claimed=%v: %v", claimed, err)
	}
	humanEvidence := fmt.Sprintf(`{"evidence":[{"questionId":%q,"score":80}]}`, secondQuestion)
	evaluationPath := codingPath + "/evaluation"
	request(http.MethodPost, evaluationPath, "company",
		fmt.Sprintf(`{"evidence":[{"questionId":%q,"passedCases":1,"totalCases":1}]}`, question), http.StatusConflict)
	request(http.MethodPost, evaluationPath, "company", humanEvidence, http.StatusNoContent)
	_, _, status, _ = load(3)
	if status != "pending_grading" {
		t.Fatalf("human evidence alone finalized the attempt: %s", status)
	}
	if claimed, err := repo.GradeNextCodeAttempt(ctx, runner); !claimed || err != nil {
		t.Fatalf("grade mixed attempt: claimed=%v: %v", claimed, err)
	}
	request(http.MethodPost, evaluationPath, "company", humanEvidence, http.StatusNoContent)
	mixedReview := request(http.MethodGet, evaluationPath, "company", "", http.StatusOK)
	for _, want := range []string{`"status":"scored"`, `"passedCases":1`, `"score":80`} {
		if !strings.Contains(string(mixedReview), want) {
			t.Fatalf("mixed evidence missing %s: %s", want, mixedReview)
		}
	}
	// Restore the original coding fixture for the existing advancement checks.
	exec(`UPDATE assessment_attempts
		SET selected_content = jsonb_set(selected_content, '{0,questions,1,format}', '"code"'),
			status = 'pending_grading', code_grading_retry_at = NULL, non_code_evidence = NULL,
			final_score = NULL, evaluated_at = NULL, final_evidence = NULL
		WHERE id = $1::uuid`, id)
	if claimed, err := repo.GradeNextCodeAttempt(ctx, runner); !claimed || err != nil {
		t.Fatalf("grade coding attempt: claimed=%v: %v", claimed, err)
	}
	if claimed, err := repo.GradeNextCodeAttempt(ctx, runner); claimed || err != nil {
		t.Fatalf("repeat grading sweep: claimed=%v: %v", claimed, err)
	}
	_, _, status, _ = load(3)
	if status != "scored" {
		t.Fatalf("expected automatically scored coding evidence, got %s", status)
	}
	score := 50
	assertStage(3, "held", &score)
	review := request(http.MethodGet, codingPath+"/evaluation", "company", "", http.StatusOK)
	for _, want := range []string{`"finalScore":50`, `"passedCases":1`, `"totalCases":1`, question} {
		if !strings.Contains(string(review), want) {
			t.Fatalf("coding evidence missing %s: %s", want, review)
		}
	}
	for _, suffix := range []string{"0", "1"} {
		interviewID := "00000000-0000-0000-0000-00000000003" + suffix
		for range 2 {
			request(http.MethodPost, "/interviews/"+interviewID+"/outcome", "company", `{"outcome":"held"}`, http.StatusOK)
		}
		sweep()
		var outcome string
		var interviewScore *int
		if err := pool.QueryRow(ctx, "SELECT outcome, score FROM interviews WHERE id = $1::uuid", interviewID).
			Scan(&outcome, &interviewScore); err != nil {
			t.Fatal(err)
		}
		if outcome != "held" || (suffix == "0" && interviewScore != nil) ||
			(suffix == "1" && (interviewScore == nil || *interviewScore != 75)) {
			t.Fatalf("interview %s outcome=%s score=%v", suffix, outcome, interviewScore)
		}
	}
	reconcile := func() {
		t.Helper()
		if err := database.ReconcileAdvancement(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	stageState := func(order int, want string) string {
		t.Helper()
		var id, status string
		err := pool.QueryRow(ctx, `SELECT se.id::text,se.status FROM stage_executions se
			JOIN pipeline_stages s ON s.id=se.stage_id WHERE s.stage_order=$1`, order).Scan(&id, &status)
		if err != nil || status != want {
			t.Fatalf("stage %d: got %s, want %s: %v", order, status, want, err)
		}
		return id
	}
	exec(`
		UPDATE stage_executions SET status='locked' WHERE stage_id IN (
			SELECT id FROM pipeline_stages WHERE stage_order IN (1,5));
		INSERT INTO stage_transitions (id,pipeline_version_id,from_stage_id,to_stage_id)
		SELECT gen_random_uuid(), p.version_id, p.id, n.id FROM pipeline_stages p
		JOIN pipeline_stages n ON n.version_id=p.version_id AND n.stage_order=5
		WHERE p.stage_order IN (2,3);
	`)
	exec(`UPDATE pipeline_stages SET advancement_rule='manual' WHERE stage_order=3`)
	reconcile()
	manualCoding := "/stage-executions/" + stageState(3, "held") + "/decisions"
	stageState(5, "locked")
	pass := `{"decision":"pass","decisionType":"manual","reason":"reviewed","expectedStatus":"held"}`
	request(http.MethodPost, manualCoding, "company", pass, http.StatusOK)
	stageState(3, "passed")
	stageState(5, "locked")
	// Replay the finalized evidence in a fresh automatic-decision fixture.
	exec(`
		UPDATE stage_executions se SET status='held', decided_at=NULL, decided_by=NULL,
			decision_type=NULL, decision_reason=NULL, decision_history='[]'
		FROM pipeline_stages s WHERE se.stage_id=s.id AND s.stage_order=3;
		UPDATE pipeline_stages SET advancement_rule='completion' WHERE stage_order=3;
	`)
	reconcile()
	stageState(3, "passed")
	stageState(5, "locked")
	manualPath := "/stage-executions/" + stageState(2, "held") + "/decisions"
	// An attempt keeps its award even if the stage configuration changes.
	exec(`UPDATE test_configurations
		SET configuration = configuration #- '{definition,amarat}'
		WHERE stage_id = '00000000-0000-0000-0000-000000000012'`)
	reject := `{"decision":"reject","decisionType":"manual","reason":"reviewed","expectedStatus":"held"}`
	type response struct {
		code int
		body string
	}
	replies := make(chan response, 2)
	for range 2 {
		go func() {
			req := httptest.NewRequest(http.MethodPost, "/v1"+manualPath, strings.NewReader(pass))
			req.Header.Set("Content-Type", "application/json")
			req.AddCookie(&http.Cookie{Name: "amara_session", Value: "company"})
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)
			replies <- response{res.Code, res.Body.String()}
		}()
	}
	first, second := <-replies, <-replies
	if first.code != 200 || first != second || !strings.Contains(first.body, `"scoreAtDecision":null`) {
		t.Fatalf("concurrent behavioral pass: %+v vs %+v", first, second)
	}
	// The same decision is idempotent; the opposite one is refused, not echoed.
	if retry := request(http.MethodPost, manualPath, "company", pass, http.StatusOK); string(retry) != first.body {
		t.Fatalf("repeated decision changed the result: %s", retry)
	}
	request(http.MethodPost, manualPath, "company", reject, http.StatusConflict)
	var awards int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM candidate_amarat
		WHERE amara_title='Communication' AND score IS NULL
		AND cand_id='00000000-0000-0000-0000-000000000001'
		AND module_id='00000000-0000-0000-0000-000000000020'`).Scan(&awards); err != nil || awards != 1 {
		t.Fatalf("scoreless award count = %d: %v", awards, err)
	}
	request(http.MethodPost, manualPath, "company",
		`{"decision":"reject","decisionType":"override","reason":"reviewed","expectedStatus":"held"}`, http.StatusBadRequest)
	stageState(5, "available")
	rejected := request(http.MethodPost, "/stage-executions/"+stageState(4, "held")+"/decisions", "company", reject, http.StatusOK)
	if !strings.Contains(string(rejected), `"status":"rejected"`) || !strings.Contains(string(rejected), `"scoreAtDecision":null`) {
		t.Fatalf("behavioral rejection: %s", rejected)
	}
	reconcile()
	stageState(5, "cancelled")

	// Reset the fixture to exercise the independent missed-outcome scenario.
	exec(`
		UPDATE applications SET status='admitted';
		UPDATE pipeline_executions SET status='active',rejection_feedback=NULL;
		UPDATE stage_executions se SET status='available' FROM pipeline_stages s
		WHERE s.id=se.stage_id AND s.stage_order=1;
		UPDATE pipeline_stages SET advancement_rule='threshold', score_threshold=90,
			below_threshold_action='hold' WHERE stage_order=1;
	`)
	reconcile()
	reconcile()
	stageState(1, "rejected")
	var rejectedApp bool
	if err := pool.QueryRow(ctx, `SELECT a.status='rejected' AND se.decision_type='missed'
		AND jsonb_array_length(se.decision_history)=1 AND pe.rejection_feedback->>'status'='pending'
		FROM applications a JOIN pipeline_executions pe ON pe.application_id=a.id
		JOIN stage_executions se ON se.pipeline_execution_id=pe.id
		JOIN pipeline_stages s ON s.id=se.stage_id WHERE s.stage_order=1`).Scan(&rejectedApp); err != nil || !rejectedApp {
		t.Fatalf("missed outcome under hold policy: rejected=%v: %v", rejectedApp, err)
	}

	// Simulate a separate run with only the completed behavioral interview outstanding.
	exec(`
		UPDATE applications SET status='admitted';
		UPDATE pipeline_executions SET status='active',rejection_feedback=NULL;
		UPDATE stage_executions se SET status=CASE WHEN s.stage_order=6 THEN 'held' ELSE 'passed' END
		FROM pipeline_stages s WHERE s.id=se.stage_id;
	`)
	interviewStage := stageState(6, "held")
	bulk := fmt.Sprintf(`{"stageExecutionIds":[%q],"decision":"pass","decisionType":"manual","reason":"reviewed"}`, interviewStage)
	bulkPath := "/pipeline-stages/00000000-0000-0000-0000-000000000016/decisions"
	request(http.MethodPost, bulkPath, "company", bulk, http.StatusOK)
	request(http.MethodPost, bulkPath, "company", bulk, http.StatusOK)
	reconcile()
	var finalist bool
	if err := pool.QueryRow(ctx, `SELECT a.status='finalist' AND pe.status='completed'
		AND jsonb_array_length(se.decision_history)=1 AND se.score_at_decision IS NULL
		FROM applications a JOIN pipeline_executions pe ON pe.application_id=a.id
		JOIN stage_executions se ON se.pipeline_execution_id=pe.id WHERE se.id=$1::uuid`, interviewStage).
		Scan(&finalist); err != nil || !finalist {
		t.Fatalf("finalist after behavioral interview: finalist=%v: %v", finalist, err)
	}
	exec(`
		UPDATE job_postings SET finalist_target=2;
		UPDATE applications SET status='admitted', nice_to_have_score=75;
		UPDATE pipeline_executions SET status='active';
		UPDATE pipeline_stages SET advancement_rule='threshold', score_threshold=90 WHERE stage_order=7;
		UPDATE stage_executions SET status='held' WHERE stage_id='00000000-0000-0000-0000-000000000017';
		UPDATE interviews SET status='completed', outcome='held', score=80
		WHERE id='00000000-0000-0000-0000-000000000031';
	`)
	dashboardPath := "/jobs/00000000-0000-0000-0000-000000000003/pipeline/dashboard"
	request(http.MethodGet, dashboardPath, "candidate", "", http.StatusForbidden)
	dashboard := string(request(http.MethodGet, dashboardPath, "company", "", http.StatusOK))
	for _, want := range []string{`"finalistTarget":2`, `"niceToHaveScore":75`, `"percentile":100`} {
		if !strings.Contains(dashboard, want) {
			t.Fatalf("dashboard missing %s: %s", want, dashboard)
		}
	}
	if strings.Contains(dashboard, "candidate@example.test") || strings.Contains(dashboard, "00000000-0000-0000-0000-000000000001") {
		t.Fatalf("dashboard exposes candidate identity: %s", dashboard)
	}
	thresholdPath := "/pipeline-stages/00000000-0000-0000-0000-000000000017/threshold"
	preview := request(http.MethodPost, thresholdPath+"/preview", "company",
		`{"threshold":80,"expectedThreshold":90}`, http.StatusOK)
	if !strings.Contains(string(preview), `"status":"passed"`) {
		t.Fatalf("threshold preview did not project a pass: %s", preview)
	}
	stageState(7, "held")
	request(http.MethodPut, thresholdPath, "company",
		`{"threshold":80,"expectedThreshold":90,"preview":[]}`, http.StatusConflict)
	apply := fmt.Sprintf(`{"threshold":80,"expectedThreshold":90,"preview":%s}`, preview)
	request(http.MethodPut, thresholdPath, "company", apply, http.StatusOK)
	stageState(7, "passed")
	request(http.MethodPut, thresholdPath, "company", apply, http.StatusConflict)
	var audited bool
	if err := pool.QueryRow(ctx, `SELECT count(*)=1 FROM pipeline_threshold_changes
		WHERE previous_threshold=90 AND new_threshold=80`).Scan(&audited); err != nil || !audited {
		t.Fatalf("threshold audit recorded=%v: %v", audited, err)
	}

	// A completion-rule stage cannot advance until its submitted assessment is graded.
	exec(`
		UPDATE applications SET status='admitted';
		UPDATE pipeline_executions SET status='active', completed_at=NULL;
		UPDATE stage_executions se SET status='pending_grading' FROM pipeline_stages s
		WHERE se.stage_id=s.id AND s.stage_order=5;
		UPDATE pipeline_stages SET advancement_rule='completion' WHERE stage_order=5;
	`)
	finalAttempt, _, _, _ := load(5)
	exec(`UPDATE assessment_attempts SET status='pending_grading', evaluated_at=NULL,
		final_score=NULL, final_evidence=NULL WHERE id=$1::uuid`, finalAttempt)
	stageState(5, "pending_grading")
	if err := database.ReconcileAdvancement(ctx, pool); err != nil {
		t.Fatal(err)
	}
	stageState(5, "pending_grading")
	score = 80
	lateEvidence := []database.QuestionEvidence{{Score: &score}}
	if err := pool.QueryRow(ctx, `SELECT md5($1::text||':1:1')::uuid::text`, finalAttempt).
		Scan(&lateEvidence[0].QuestionID); err != nil {
		t.Fatal(err)
	}
	finalPath := "/assessment-attempts/" + finalAttempt
	request(http.MethodPost, finalPath+"/evaluation", "company",
		fmt.Sprintf(`{"evidence":[{"questionId":%q,"score":80}]}`, lateEvidence[0].QuestionID), http.StatusNoContent)
	if err := database.ReconcileAdvancement(ctx, pool); err != nil {
		t.Fatal(err)
	}
	stageState(5, "passed")
	var pipelineStatus string
	if err := pool.QueryRow(ctx, `SELECT status FROM pipeline_executions`).Scan(&pipelineStatus); err != nil || pipelineStatus != "completed" {
		t.Fatalf("pipeline status after final stage = %s: %v", pipelineStatus, err)
	}
	var persisted bool
	if err := pool.QueryRow(ctx, `SELECT passed AND score=80 AND scored_at IS NOT NULL
		FROM assessment_results WHERE attempt_id=$1::uuid`, finalAttempt).Scan(&persisted); err != nil || !persisted {
		t.Fatalf("late grading result persisted=%v: %v", persisted, err)
	}
	exec(`UPDATE applications SET status='admitted'; UPDATE pipeline_executions SET status='active',completed_at=NULL`)
	exec(`UPDATE pipeline_stages SET advancement_rule='manual' WHERE stage_order=5`)
	exec(`UPDATE stage_executions SET status='pending_grading'
		WHERE stage_id=(SELECT id FROM pipeline_stages WHERE stage_order=5)`)
	exec(`UPDATE assessment_attempts SET status='pending_grading', evaluated_at=NULL,
		final_score=NULL, final_evidence=NULL WHERE id=$1::uuid`, finalAttempt)
	if _, err := pool.Exec(ctx, `DELETE FROM assessment_results WHERE attempt_id=$1::uuid`, finalAttempt); err != nil {
		t.Fatal(err)
	}
	request(http.MethodPost, finalPath+"/evaluation", "company",
		fmt.Sprintf(`{"evidence":[{"questionId":%q,"score":80}]}`, lateEvidence[0].QuestionID), http.StatusNoContent)
	if err := database.ReconcileAdvancement(ctx, pool); err != nil {
		t.Fatal(err)
	}
	stageState(5, "held")
	if err := pool.QueryRow(ctx, `SELECT passed IS NULL AND score=80
		FROM assessment_results WHERE attempt_id=$1::uuid`, finalAttempt).Scan(&persisted); err != nil || !persisted {
		t.Fatalf("held assessment result persisted without a pass/fail outcome=%v: %v", persisted, err)
	}
	// Recover a scored held attempt created before held results were persisted.
	exec(`DELETE FROM assessment_results WHERE attempt_id=$1::uuid`, finalAttempt)
	repairSQL, err := os.ReadFile("../../../../supabase/migrations/20261202000004_assessment_results_held_disclosure.sql")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		exec(string(repairSQL))
	}

	var releaseQueue struct {
		Data []database.AssessmentResultRelease `json:"data"`
	}
	if err := json.Unmarshal(request(http.MethodGet, "/grading/assessment-results/pending-release?limit=20&offset=0",
		"company", "", http.StatusOK), &releaseQueue); err != nil {
		t.Fatal(err)
	}
	queuedForRelease := false
	for _, item := range releaseQueue.Data {
		if item.AttemptID == finalAttempt {
			queuedForRelease = item.CanRelease && item.Draft == ""
		}
	}
	if !queuedForRelease {
		t.Fatalf("scored result without an AI feedback draft was not queued for release: %+v", releaseQueue.Data)
	}
	request(http.MethodPost, "/assessment-attempts/"+finalAttempt+"/result-disclosure", "company",
		`{"feedback":"","aiGenerated":false}`, http.StatusNoContent)
	if err := pool.QueryRow(ctx, `SELECT is_disclosed AND feedback IS NULL AND passed IS NULL
		FROM assessment_results WHERE attempt_id=$1::uuid`, finalAttempt).Scan(&persisted); err != nil || !persisted {
		t.Fatalf("result-only release persisted=%v: %v", persisted, err)
	}
	decisionQueuePath := "/grading/assessment-results/pending-decision?limit=100&offset=0"
	request(http.MethodGet, decisionQueuePath, "candidate", "", http.StatusForbidden)
	request(http.MethodGet, decisionQueuePath, "interviewer", "", http.StatusForbidden)
	request(http.MethodGet, decisionQueuePath, "orphan-company", "", http.StatusForbidden)
	if body := request(http.MethodGet, decisionQueuePath, "other-company", "", http.StatusOK); strings.Contains(string(body), finalAttempt) {
		t.Fatal("assessment decision queue exposed another company's result")
	}
	request(http.MethodGet, "/grading/assessment-results/pending-decision?limit=101", "company", "", http.StatusBadRequest)
	var decisionQueue struct {
		Data []struct {
			AttemptID        string `json:"attemptId"`
			StageExecutionID string `json:"stageExecutionId"`
			ResultReleased   bool   `json:"resultReleased"`
			Score            *int   `json:"score"`
		} `json:"data"`
	}
	if err := json.Unmarshal(request(http.MethodGet, decisionQueuePath, "company", "", http.StatusOK), &decisionQueue); err != nil {
		t.Fatal(err)
	}
	var releasedDecisionStage string
	for _, item := range decisionQueue.Data {
		if item.AttemptID == finalAttempt && item.ResultReleased && item.Score != nil && *item.Score == 80 {
			releasedDecisionStage = item.StageExecutionID
		}
	}
	if releasedDecisionStage == "" {
		t.Fatal("released result disappeared before its hiring decision")
	}
	request(http.MethodPost, "/stage-executions/"+releasedDecisionStage+"/decisions", "company",
		`{"decision":"pass","decisionType":"manual","reason":"Evidence meets requirements","expectedStatus":"held"}`, http.StatusOK)
	if err := json.Unmarshal(request(http.MethodGet, decisionQueuePath, "company", "", http.StatusOK), &decisionQueue); err != nil {
		t.Fatal(err)
	}
	for _, item := range decisionQueue.Data {
		if item.AttemptID == finalAttempt {
			t.Fatal("decided assessment remains in the pending decision queue")
		}
	}
	exec(`UPDATE pipeline_stages SET advancement_rule='completion' WHERE stage_order=5;
		UPDATE stage_executions SET status='passed'
		WHERE stage_id=(SELECT id FROM pipeline_stages WHERE stage_order=5)`)

	// Absence holds its stage for review and must not be converted to a failed score.
	exec(`UPDATE applications SET status='admitted'; UPDATE pipeline_executions SET status='active', completed_at=NULL`)
	for _, test := range []struct{ interview, stage, outcome string }{
		{"00000000-0000-0000-0000-000000000030", "00000000-0000-0000-0000-000000000016", "candidate_absent"},
		{"00000000-0000-0000-0000-000000000031", "00000000-0000-0000-0000-000000000017", "interviewer_absent"},
	} {
		exec(`UPDATE interviews SET status='confirmed',outcome=NULL WHERE id=$1::uuid`, test.interview)
		exec(`UPDATE stage_executions SET status='available' WHERE stage_id=$1::uuid`, test.stage)
		request(http.MethodPost, "/interviews/"+test.interview+"/outcome", "company", fmt.Sprintf(`{"outcome":%q}`, test.outcome), http.StatusOK)
		if err := database.ReconcileAdvancement(ctx, pool); err != nil {
			t.Fatal(err)
		}
		var status string
		if err := pool.QueryRow(ctx, `SELECT status FROM stage_executions WHERE stage_id=$1::uuid`, test.stage).Scan(&status); err != nil || status != "held" {
			t.Fatalf("%s must hold for manager review: status=%q err=%v", test.outcome, status, err)
		}
	}
}

type codeRunStub struct{ fail bool }

func (s codeRunStub) RunGradingCase(_ context.Context, _, _, input string) (domain.CodeGradingResult, error) {
	if s.fail {
		return domain.CodeGradingResult{}, errors.New("provider unavailable")
	}
	return domain.CodeGradingResult{Output: input, Succeeded: true, RuntimeMs: new(int64(17))}, nil
}
