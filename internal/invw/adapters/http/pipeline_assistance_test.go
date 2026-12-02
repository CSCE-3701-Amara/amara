package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	authdomain "github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	authports "github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
	"github.com/CSCE-3701-Amara/amara/internal/invw/ports"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
	"github.com/gin-gonic/gin"
)

type starterPipelineAssistance struct {
	ports.DisabledAssistance
	request ports.PipelineDraftRequest
	err     error
}

func (s *starterPipelineAssistance) DraftPipeline(_ context.Context, request ports.PipelineDraftRequest) (ports.PipelineGraphProposal, error) {
	s.request = request
	if s.err != nil {
		return ports.PipelineGraphProposal{}, s.err
	}
	return ports.PipelineGraphProposal{
		Summary: "Starter assessment pipeline",
		Stages: []ports.PipelineStageProposal{
			{Name: "Initial assessment", Type: domain.AssessmentStage, ModuleIDs: []string{request.AvailableModules[0].ID}},
			{Name: "Follow-up assessment", Type: domain.AssessmentStage, ModuleIDs: []string{request.AvailableModules[1].ID}},
		}, Links: []ports.PipelineLinkProposal{{FromIndex: 0, ToIndex: 1}},
	}, nil
}

type starterPipelineSession string

func (s starterPipelineSession) ValidateSession(context.Context, string) (authports.Identity, error) {
	return authports.Identity{CompanyID: string(s), AccountType: authdomain.AccountTypeCompany}, nil
}

func TestPipelineAIDraftWorksWithoutCompanyModulesInterviewersOrSeniority(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	const company = "00000000-0000-0000-0000-000000000010"
	const job = "00000000-0000-0000-0000-000000000020"
	if _, err := pool.Exec(ctx, `INSERT INTO companies(id,email,password_hash,salt,legal_name)
		VALUES($1::uuid,'ai-starter@example.test','','','AI Starter')`, company); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO job_postings(id,company_id,title) VALUES($1::uuid,$2::uuid,'Engineer')`, job, company); err != nil {
		t.Fatal(err)
	}
	repository := database.NewPipelineRepository(pool)
	draft, err := repository.Create(ctx, company, job)
	if err != nil {
		t.Fatal(err)
	}
	provider := &starterPipelineAssistance{}
	router := gin.New()
	NewPipelineHandlerWithAssistance(repository, database.NewModuleRepository(pool), starterPipelineSession(company), provider).RegisterRoutes(router.Group("/v1"))
	request := httptest.NewRequest(http.MethodPost, "/v1/jobs/"+job+"/pipeline/ai-draft", strings.NewReader(`{"confirmThirdPartyUse":true}`))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: "amara_session", Value: "test-session"})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if len(provider.request.AvailableModules) != 42 || len(provider.request.SeniorityLevels) == 0 || provider.request.LiveInterviewAvailable {
		t.Fatalf("incomplete automatic context: %+v", provider.request)
	}
	encoded, err := json.Marshal(provider.request)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "test_cases") || strings.Contains(string(encoded), "expected_output") {
		t.Fatal("private test data was sent to AI")
	}
	var result struct {
		Graph domain.Graph `json:"graph"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Graph.Stages) != 2 || len(result.Graph.Links) != 1 {
		t.Fatalf("incomplete graph: %+v", result.Graph)
	}
	if saved, err := repository.GraphDraft(ctx, company, draft.VersionID); err != nil || saved != nil {
		t.Fatalf("generation unexpectedly overwrote graph: %s, %v", saved, err)
	}

	provider.err = ports.ErrAssistanceQuotaExceeded
	request = httptest.NewRequest(http.MethodPost, "/v1/jobs/"+job+"/pipeline/ai-draft", strings.NewReader(`{"confirmThirdPartyUse":true}`))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: "amara_session", Value: "test-session"})
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), `"code":"ai_quota_exhausted"`) {
		t.Fatalf("quota error status=%d body=%s", response.Code, response.Body.String())
	}
	if saved, err := repository.GraphDraft(ctx, company, draft.VersionID); err != nil || saved != nil {
		t.Fatalf("quota failure changed graph: %s, %v", saved, err)
	}
}

func TestBuildAIPipelineGraphCreatesCompleteHumanControlledDraft(t *testing.T) {
	moduleID := "00000000-0000-0000-0000-000000000010"
	interviewerID := "00000000-0000-0000-0000-000000000020"
	proposal := ports.PipelineGraphProposal{
		Summary: "A role-based assessment followed by a structured interview.",
		Stages: []ports.PipelineStageProposal{
			{Name: "Technical assessment", Type: domain.AssessmentStage, ModuleIDs: []string{moduleID}},
			{Name: "Behavioral interview", Type: domain.LiveInterviewStage, Competencies: []string{"Ownership", "Communication"}, InterviewMinutes: 45},
		},
		Links: []ports.PipelineLinkProposal{{FromIndex: 0, ToIndex: 1}},
	}
	graph, err := buildAIPipelineGraph(proposal, map[string]database.ModuleSummary{
		moduleID: {ID: moduleID, Name: "Backend coding", Type: "coding"},
	}, []string{interviewerID}, time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if len(graph.Stages) != 2 || len(graph.Links) != 1 {
		t.Fatalf("draft graph is incomplete: %+v", graph)
	}
	for _, stage := range graph.Stages {
		if stage.Rule != "manual" || stage.ScoreThreshold != nil || stage.Below != "hold" {
			t.Fatalf("AI must not assign advancement or scoring rules: %+v", stage)
		}
	}
	if graph.Stages[1].Interview == nil || !graph.Stages[1].Interview.Behavioral || graph.Stages[1].Interview.Threshold != nil {
		t.Fatalf("behavioral interview should have no AI score threshold: %+v", graph.Stages[1])
	}
}

func TestBuildAIPipelineGraphRejectsUnsafeOrIncompleteProposals(t *testing.T) {
	moduleID := "00000000-0000-0000-0000-000000000010"
	available := map[string]database.ModuleSummary{
		moduleID: {ID: moduleID, Name: "Screen", Type: "behavioral"},
	}
	valid := ports.PipelineGraphProposal{
		Stages: []ports.PipelineStageProposal{
			{Name: "First", Type: domain.AssessmentStage, ModuleIDs: []string{moduleID}},
			{Name: "Second", Type: domain.AssessmentStage, ModuleIDs: []string{moduleID}},
		},
		Links: []ports.PipelineLinkProposal{{FromIndex: 0, ToIndex: 1}},
	}
	cases := []struct {
		name     string
		proposal ports.PipelineGraphProposal
		modules  map[string]database.ModuleSummary
		people   []string
	}{
		{name: "unknown module", proposal: ports.PipelineGraphProposal{Stages: []ports.PipelineStageProposal{
			{Name: "First", Type: domain.AssessmentStage, ModuleIDs: []string{moduleID}},
			{Name: "Second", Type: domain.AssessmentStage, ModuleIDs: []string{"00000000-0000-0000-0000-000000000099"}},
		}, Links: valid.Links}, modules: available},
		{name: "cycle", proposal: ports.PipelineGraphProposal{Stages: valid.Stages, Links: []ports.PipelineLinkProposal{{FromIndex: 0, ToIndex: 1}, {FromIndex: 1, ToIndex: 0}}}, modules: available},
		{name: "disconnected stage", proposal: ports.PipelineGraphProposal{Stages: valid.Stages, Links: nil}, modules: available},
		{name: "duplicate names", proposal: ports.PipelineGraphProposal{Stages: []ports.PipelineStageProposal{
			{Name: "Same", Type: domain.AssessmentStage, ModuleIDs: []string{moduleID}},
			{Name: "same", Type: domain.AssessmentStage, ModuleIDs: []string{moduleID}},
		}, Links: valid.Links}, modules: available},
		{name: "unassigned interview", proposal: ports.PipelineGraphProposal{Stages: []ports.PipelineStageProposal{
			{Name: "First", Type: domain.LiveInterviewStage, Competencies: []string{"Communication"}},
			{Name: "Second", Type: domain.AssessmentStage, ModuleIDs: []string{moduleID}},
		}, Links: valid.Links}, modules: available},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := buildAIPipelineGraph(tc.proposal, tc.modules, tc.people, time.Now()); err == nil {
				t.Fatal("unsafe pipeline proposal must be rejected")
			}
		})
	}
}

func TestValidSeniorityLevelsBoundsAndDeduplicates(t *testing.T) {
	levels := []string{"Mid", "Senior"}
	if !validSeniorityLevels(levels) || levels[0] != "Mid" {
		t.Fatalf("valid levels rejected: %v", levels)
	}
	if validSeniorityLevels([]string{"entry", " ENTRY "}) {
		t.Fatal("duplicate levels should be rejected")
	}
	if validSeniorityLevels([]string{""}) {
		t.Fatal("empty levels should be rejected")
	}
}

func TestPipelineDraftRequiresExternalDataConfirmation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Params = gin.Params{{Key: "id", Value: "00000000-0000-0000-0000-000000000010"}}
	ctx.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"seniorityLevels":["Senior"],"interviewerIds":[],"confirmThirdPartyUse":false}`))
	handler := &PipelineHandler{modules: &database.ModuleRepository{}, assistance: ports.DisabledAssistance{}}
	handler.draftGraphWithAI(ctx)
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unconfirmed pipeline data transfer returned %d", recorder.Code)
	}
}
