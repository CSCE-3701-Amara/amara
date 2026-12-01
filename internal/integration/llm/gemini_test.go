package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/invw/ports"
)

func testGemini(t *testing.T, handler http.HandlerFunc) *Gemini {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return &Gemini{apiKey: "secret-key", model: "gemini-test", url: server.URL, client: &http.Client{Timeout: time.Second}}
}

func TestGeminiReviewResponseUsesStructuredOutputWithoutPuttingKeyInURL(t *testing.T) {
	provider := testGemini(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.RawQuery != "" || r.Header.Get("x-goog-api-key") != "secret-key" {
			t.Errorf("request method/url/auth = %s %s %q", r.Method, r.URL, r.Header.Get("x-goog-api-key"))
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), `"responseJsonSchema"`) || !strings.Contains(string(body), "safe aggregate") {
			t.Errorf("request did not use structured JSON output or execution evidence: %s", body)
		}
		var requestBody struct {
			GenerationConfig struct {
				ThinkingConfig struct {
					ThinkingLevel string `json:"thinkingLevel"`
				} `json:"thinkingConfig"`
			} `json:"generationConfig"`
		}
		if err := json.Unmarshal(body, &requestBody); err != nil {
			t.Fatal(err)
		}
		if requestBody.GenerationConfig.ThinkingConfig.ThinkingLevel != "low" {
			t.Errorf("request thinking level = %q, want low", requestBody.GenerationConfig.ThinkingConfig.ThinkingLevel)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"{\"observations\":[{\"criterion\":\"Clarity\",\"evidence\":\"The answer explains the tradeoff.\",\"suggested_feedback\":\"Explain the decision steps more clearly.\"}],\"candidate_feedback_draft\":\"Your answer gives a concrete example.\"}"}]}}]}`)
	})
	review, err := provider.ReviewResponse(context.Background(), ports.ResponseReviewRequest{
		SchemaVersion: "v1", Question: "Explain the tradeoff", Response: "I selected option A", Criteria: []string{"Clarity"}, ExecutionEvidence: "safe aggregate: 2 of 3 cases passed",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(review.Observations) != 1 || review.Observations[0].Criterion != "Clarity" || review.CandidateFeedbackDraft == "" {
		t.Fatalf("unexpected review: %+v", review)
	}
}

func TestGeminiDraftPipelineReturnsACompleteGraphProposal(t *testing.T) {
	provider := testGemini(t, func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), "seniority_levels") || !strings.Contains(string(body), "designer_instructions") || !strings.Contains(string(body), "available_modules") {
			t.Errorf("pipeline context was omitted from Gemini request: %s", body)
		}
		_, _ = io.WriteString(w, `{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"{\"summary\":\"Technical screen followed by interview.\",\"stages\":[{\"name\":\"Technical screen\",\"type\":\"assessment\",\"module_ids\":[\"module-1\"],\"competencies\":[],\"interview_minutes\":0},{\"name\":\"Interview\",\"type\":\"live_interview\",\"module_ids\":[],\"competencies\":[\"Communication\"],\"interview_minutes\":45}],\"links\":[{\"from_index\":0,\"to_index\":1}]}"}]}}]}`)
	})
	proposal, err := provider.DraftPipeline(context.Background(), ports.PipelineDraftRequest{
		SchemaVersion: "v1", ListingTitle: "Backend engineer", ListingDescription: "Build distributed services.",
		DesignerInstructions: "Use a practical first step.", SeniorityLevels: []string{"senior"},
		AvailableModules: []ports.PipelineModuleOption{{ID: "module-1", Name: "Coding", Type: "coding"}}, LiveInterviewAvailable: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(proposal.Stages) != 2 || len(proposal.Links) != 1 || proposal.Stages[0].ModuleIDs[0] != "module-1" {
		t.Fatalf("incomplete graph proposal: %+v", proposal)
	}
}

func TestGeminiProviderErrorsAreSanitizedAndRetryableWhenAppropriate(t *testing.T) {
	provider := testGemini(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"error":{"message":"secret prompt and secret-key"}}`)
	})
	_, err := provider.DraftBehavioralQuestions(context.Background(), ports.BehavioralDraftRequest{Count: 1})
	var providerErr *ProviderError
	if !errors.As(err, &providerErr) || !providerErr.Retryable {
		t.Fatalf("expected retryable provider error, got %T %v", err, err)
	}
	if strings.Contains(err.Error(), "secret prompt") || strings.Contains(err.Error(), "secret-key") {
		t.Fatalf("provider error leaked request or secret data: %v", err)
	}
}

func TestGeminiRejectsMalformedAndTruncatedOutput(t *testing.T) {
	for _, tc := range []struct {
		name   string
		finish string
		text   string
	}{
		{name: "invalid json", finish: "STOP", text: "not-json"},
		{name: "truncated", finish: "MAX_TOKENS", text: `{"questions":[]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider := testGemini(t, func(w http.ResponseWriter, _ *http.Request) {
				_, _ = fmt.Fprintf(w, `{"candidates":[{"finishReason":%q,"content":{"parts":[{"text":%q}]}}]}`, tc.finish, tc.text)
			})
			_, err := provider.DraftBehavioralQuestions(context.Background(), ports.BehavioralDraftRequest{Count: 1})
			if err == nil {
				t.Fatal("invalid provider output must be rejected")
			}
		})
	}
}

func TestNewGeminiRequiresHTTPSAndAKey(t *testing.T) {
	for _, cfg := range []GeminiConfig{
		{APIKey: "key", Model: "gemini-test", ModelsEndpoint: "http://example.com"},
		{Model: "gemini-test", ModelsEndpoint: "https://example.com"},
	} {
		if _, err := NewGemini(cfg); err == nil {
			t.Fatalf("invalid Gemini configuration should fail: %+v", cfg)
		}
	}
}
