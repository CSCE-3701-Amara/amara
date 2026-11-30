package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
)

func TestCandidateFeatureRoutesRequireCandidateSession(t *testing.T) {
	const id = "b7195eb6-2ea5-4b95-935a-50cece8d8450"
	sessions := trackingSessionValidator{}
	router := gin.New()
	group := router.Group("/v1")
	auth := authhttp.CandidateAuth(sessions)
	NewAssessmentResultHandler(nil, auth).RegisterRoutes(group)

	for _, route := range []struct {
		method string
		path   string
	}{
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
}
