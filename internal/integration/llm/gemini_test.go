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
	provider.client.Timeout = 3 * time.Second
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

func TestGeminiDraftPipelineRetriesTemporaryProviderFailures(t *testing.T) {
	calls := 0
	var originalBody string
	provider := testGemini(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		body, _ := io.ReadAll(r.Body)
		if calls == 1 {
			originalBody = string(body)
		} else if string(body) != originalBody {
			t.Error("retry changed the generation request")
		}
		if calls < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, `{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"{\"summary\":\"Recovered\",\"stages\":[],\"links\":[]}"}]}}]}`)
	})
	provider.client.Timeout = 3 * time.Second
	result, err := provider.DraftPipeline(context.Background(), ports.PipelineDraftRequest{})
	if err != nil || calls != 3 || result.Summary != "Recovered" {
		t.Fatalf("calls=%d summary=%q error=%v", calls, result.Summary, err)
	}
}

func TestGeminiRetryLimitsAndPermanentFailures(t *testing.T) {
	for _, tc := range []struct{ status, wantCalls int }{
		{http.StatusBadRequest, 1},
		{http.StatusUnauthorized, 1},
		{http.StatusTooManyRequests, 3},
		{http.StatusServiceUnavailable, 3},
	} {
		t.Run(fmt.Sprint(tc.status), func(t *testing.T) {
			calls := 0
			provider := testGemini(t, func(w http.ResponseWriter, _ *http.Request) {
				calls++
				w.WriteHeader(tc.status)
			})
			provider.client.Timeout = 3 * time.Second
			_, err := provider.DraftPipeline(context.Background(), ports.PipelineDraftRequest{})
			var providerErr *ProviderError
			if calls != tc.wantCalls || !errors.As(err, &providerErr) || providerErr.StatusCode != tc.status {
				t.Fatalf("calls=%d error=%v", calls, err)
			}
		})
	}
}

func TestGeminiDoesNotWaitPastTotalTimeout(t *testing.T) {
	calls := 0
	provider := testGemini(t, func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	provider.client.Timeout = 50 * time.Millisecond
	_, err := provider.DraftPipeline(context.Background(), ports.PipelineDraftRequest{})
	var providerErr *ProviderError
	if !errors.As(err, &providerErr) || providerErr.StatusCode != http.StatusServiceUnavailable || calls != 1 {
		t.Fatalf("calls=%d error=%v", calls, err)
	}
}

func TestGeminiRetriesAStalledRequestWithinTotalBudget(t *testing.T) {
	calls := 0
	provider := testGemini(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			_, _ = io.Copy(io.Discard, r.Body)
			<-r.Context().Done()
			return
		}
		_, _ = io.WriteString(w, `{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"{\"summary\":\"Recovered\",\"stages\":[],\"links\":[]}"}]}}]}`)
	})
	provider.client.Timeout = 1800 * time.Millisecond
	result, err := provider.DraftPipeline(context.Background(), ports.PipelineDraftRequest{})
	if err != nil || calls != 2 || result.Summary != "Recovered" {
		t.Fatalf("calls=%d summary=%q error=%v", calls, result.Summary, err)
	}
}

func TestGeminiDoesNotRetryExhaustedQuotaOrLongProviderDelays(t *testing.T) {
	for _, tc := range []struct{ name, retryAfter, body string }{
		{"daily quota", "", `{"error":{"message":"secret prompt and secret-key","details":[{"@type":"type.googleapis.com/google.rpc.QuotaFailure","violations":[{"quotaId":"GenerateRequestsPerDayPerProjectPerModel-FreeTier"}]}]}}`},
		{"retry info", "", `{"error":{"details":[{"@type":"type.googleapis.com/google.rpc.RetryInfo","retryDelay":"28000s"}]}}`},
		{"retry header", "3600", `{}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			provider := testGemini(t, func(w http.ResponseWriter, _ *http.Request) {
				calls++
				w.Header().Set("Retry-After", tc.retryAfter)
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = io.WriteString(w, tc.body)
			})
			_, err := provider.DraftPipeline(context.Background(), ports.PipelineDraftRequest{})
			if calls != 1 || !errors.Is(err, ports.ErrAssistanceQuotaExceeded) {
				t.Fatalf("calls=%d error=%v", calls, err)
			}
			if strings.Contains(err.Error(), "secret") {
				t.Fatal("provider error leaked private content")
			}
		})
	}
}
