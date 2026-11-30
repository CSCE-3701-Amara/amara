package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	"github.com/CSCE-3701-Amara/amara/internal/cand/application"
	"github.com/CSCE-3701-Amara/amara/internal/cand/domain"
)

type candidateCredentialReader struct {
	candidateID string
}

func (r *candidateCredentialReader) List(_ context.Context, candidateID string) ([]domain.Credential, error) {
	r.candidateID = candidateID
	return []domain.Credential{}, nil
}

func TestCandidateFeatureRoutesRequireCandidateSession(t *testing.T) {
	const id = "b7195eb6-2ea5-4b95-935a-50cece8d8450"
	sessions := trackingSessionValidator{}
	reader := &candidateCredentialReader{}
	router := gin.New()
	group := router.Group("/v1")
	NewCredentialHandler(reader, sessions).RegisterRoutes(group)
	auth := authhttp.CandidateAuth(sessions)
	NewJobInterestHandler(application.NewJobInterests(nil), nil, auth).RegisterRoutes(group)
	NewAssessmentResultHandler(nil, auth).RegisterRoutes(group)

	for _, route := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/candidates/me/credentials"},
		{http.MethodGet, "/candidate/job-interests"},
		{http.MethodGet, "/jobs/saved"},
		{http.MethodGet, "/jobs/following"},
		{http.MethodPut, "/candidate/saved-postings/" + id},
		{http.MethodDelete, "/candidate/saved-postings/" + id},
		{http.MethodPut, "/candidate/followed-companies/" + id},
		{http.MethodDelete, "/candidate/followed-companies/" + id},
		{http.MethodGet, "/applications/" + id + "/assessments/results"},
	} {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			for _, tc := range []struct {
				session string
				status  int
			}{{"", http.StatusUnauthorized}, {"company", http.StatusForbidden}} {
				request := httptest.NewRequest(route.method, "/v1"+route.path+"?candidate_id="+id, nil)
				if tc.session != "" {
					request.AddCookie(&http.Cookie{Name: "amara_session", Value: tc.session})
				}
				response := httptest.NewRecorder()
				router.ServeHTTP(response, request)
				if response.Code != tc.status {
					t.Fatalf("session %q returned %d, want %d: %s", tc.session, response.Code, tc.status, response.Body)
				}
			}
		})
	}
	if reader.candidateID != "" {
		t.Fatalf("unauthorized request reached credential reader as %q", reader.candidateID)
	}

	request := httptest.NewRequest(http.MethodGet, "/v1/candidates/me/credentials?candidate_id="+id, nil)
	request.AddCookie(&http.Cookie{Name: "amara_session", Value: "candidate"})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK || reader.candidateID != "signed-in-candidate" {
		t.Fatalf("candidate identity = %q, response = %d %s", reader.candidateID, response.Code, response.Body)
	}
	var body struct {
		Data []domain.Credential `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body.Data == nil || len(body.Data) != 0 {
		t.Fatalf("empty credentials response = %s, %v", response.Body, err)
	}
}
