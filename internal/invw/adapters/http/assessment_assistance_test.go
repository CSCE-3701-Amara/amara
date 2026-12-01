package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
	"github.com/CSCE-3701-Amara/amara/internal/invw/ports"
	"github.com/gin-gonic/gin"
)

func TestBehavioralDraftRequestValidation(t *testing.T) {
	request := ports.BehavioralDraftRequest{
		RoleContext: "  Backend engineer  ", Competencies: []string{" Ownership ", "Communication"},
		Difficulty: "medium", Formats: []string{"long_text"}, Count: 2,
	}
	if err := normalizeBehavioralRequest(&request); err != nil {
		t.Fatalf("valid request rejected: %v", err)
	}
	if request.RoleContext != "Backend engineer" || request.Competencies[0] != "Ownership" || request.SchemaVersion != "v1" {
		t.Fatalf("request was not normalized: %+v", request)
	}
	valid := []ports.BehavioralQuestionProposal{
		{Prompt: "Describe a decision.", Format: "long_text", Competency: "Ownership", EvaluationCriteria: []string{"Specific evidence"}},
		{Prompt: "Describe a collaboration.", Format: "long_text", Competency: "Communication", EvaluationCriteria: []string{"Specific evidence"}},
	}
	if !validBehavioralProposals(request, valid) {
		t.Fatal("valid provider proposals were rejected")
	}
	duplicate := append([]ports.BehavioralQuestionProposal(nil), valid...)
	duplicate[1].Prompt = " describe a decision. "
	if validBehavioralProposals(request, duplicate) {
		t.Fatal("duplicate behavioral prompts should be rejected")
	}
	valid[0].Format = "video"
	if validBehavioralProposals(request, valid) {
		t.Fatal("unsupported provider format was accepted")
	}
	request.Competencies = []string{"Ownership", " ownership "}
	if normalizeBehavioralRequest(&request) == nil {
		t.Fatal("duplicate competencies should be rejected")
	}
}

func TestQuestionDraftingRequiresExplicitExternalDataConfirmation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name    string
		handler gin.HandlerFunc
		body    string
	}{
		{name: "behavioral", handler: (&ModuleHandler{assistance: ports.DisabledAssistance{}}).draftBehavioralQuestions, body: `{"role_context":"Backend role","competencies":["Ownership"],"difficulty":"medium","formats":["long_text"],"count":1,"confirmThirdPartyUse":false}`},
		{name: "coding", handler: (&ModuleHandler{assistance: ports.DisabledAssistance{}}).recommendCodingProblems, body: `{"skills":["SQL"],"difficulty_mix":{"medium":1},"confirmThirdPartyUse":false}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			tc.handler(ctx)
			if recorder.Code != http.StatusUnprocessableEntity {
				t.Fatalf("unconfirmed provider request returned %d", recorder.Code)
			}
		})
	}
}

func TestCodingRecommendationRequestAndOutputAreAllowlisted(t *testing.T) {
	input := codingRecommendationInput{
		Skills: []string{" SQL ", "Data modeling"}, DifficultyMix: map[string]int{"medium": 2}, ConfirmThirdPartyUse: true,
	}
	if err := normalizeCodingRecommendationInput(&input); err != nil || input.Skills[0] != "SQL" {
		t.Fatalf("valid request rejected or not normalized: %+v %v", input, err)
	}
	if err := normalizeCodingRecommendationInput(&codingRecommendationInput{
		Skills: []string{"SQL", " sql "}, DifficultyMix: map[string]int{"medium": 1},
	}); err == nil {
		t.Fatal("duplicate skill filters should be rejected")
	}
	allowed := map[string]database.QuestionVersion{
		"question-id:2": {ID: "question-id", Revision: 2},
	}
	valid := []ports.CodingProblemProposal{{QuestionVersionID: "question-id:2", Reason: "Matches SQL joins."}}
	if !validCodingRecommendations(valid, allowed, 5) {
		t.Fatal("eligible published version was rejected")
	}
	if !validCodingRecommendationsForMix(valid, allowed, map[string]int{"medium": 1}) {
		t.Fatal("recommendation did not satisfy the requested difficulty mix")
	}
	if validCodingRecommendationsForMix(valid, allowed, map[string]int{"hard": 1}) {
		t.Fatal("recommendation outside the requested difficulty mix was accepted")
	}
	valid[0].QuestionVersionID = "private-or-unknown:1"
	if validCodingRecommendations(valid, allowed, 5) {
		t.Fatal("unknown question version was accepted")
	}
}
