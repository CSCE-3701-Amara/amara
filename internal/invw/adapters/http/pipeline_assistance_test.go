package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
	"github.com/CSCE-3701-Amara/amara/internal/invw/ports"
	"github.com/gin-gonic/gin"
)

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
