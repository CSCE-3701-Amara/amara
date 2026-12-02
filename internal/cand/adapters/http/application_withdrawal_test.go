package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestApplicationWithdrawalRequiresCandidateAndReason(t *testing.T) {
	const applicationID = "b7195eb6-2ea5-4b95-935a-50cece8d8451"
	cases := []struct {
		name, session, id, body string
		status                  int
	}{
		{name: "anonymous", id: applicationID, body: `{"reason":"Accepted another role"}`, status: http.StatusUnauthorized},
		{name: "company", session: "company", id: applicationID, body: `{"reason":"Accepted another role"}`, status: http.StatusForbidden},
		{name: "empty reason", session: "candidate", id: applicationID, body: `{"reason":"  "}`, status: http.StatusBadRequest},
		{name: "unknown field", session: "candidate", id: applicationID, body: `{"reason":"Accepted another role","candidateId":"other"}`, status: http.StatusBadRequest},
		{name: "successful withdrawal", session: "candidate", id: applicationID, body: `{"reason":"  Accepted another role  "}`, status: http.StatusOK},
		{name: "terminal conflict", session: "candidate", id: "b7195eb6-2ea5-4b95-935a-50cece8d8452", body: `{"reason":"Accepted another role"}`, status: http.StatusConflict},
		{name: "not owned", session: "candidate", id: "b7195eb6-2ea5-4b95-935a-50cece8d8450", body: `{"reason":"Accepted another role"}`, status: http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reader := &trackingReader{}
			router := gin.New()
			NewApplicationTrackingHandler(reader, trackingSessionValidator{}).RegisterRoutes(router.Group("/v1"))
			request := httptest.NewRequest(http.MethodPost, "/v1/applications/"+tc.id+"/withdrawal", strings.NewReader(tc.body))
			request.Header.Set("Content-Type", "application/json")
			if tc.session != "" {
				request.AddCookie(&http.Cookie{Name: "amara_session", Value: tc.session})
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != tc.status {
				t.Fatalf("status = %d, want %d, body = %s", response.Code, tc.status, response.Body)
			}
			if tc.name == "successful withdrawal" {
				if reader.candidateID != "signed-in-candidate" || reader.applicationID != tc.id ||
					reader.reason != "Accepted another role" || !strings.Contains(response.Body.String(), `"status":"withdrawn"`) {
					t.Fatalf("unexpected withdrawal call/result: %+v, %s", reader, response.Body)
				}
			} else if tc.name == "not owned" {
				if reader.candidateID != "signed-in-candidate" || reader.applicationID != tc.id {
					t.Fatalf("ownership check used unexpected identity: %+v", reader)
				}
			} else if tc.name == "terminal conflict" {
				if reader.candidateID != "signed-in-candidate" || reader.applicationID != tc.id {
					t.Fatalf("conflict check used unexpected identity: %+v", reader)
				}
			} else if reader.candidateID != "" {
				t.Fatalf("reader should not be called for %s: %+v", tc.name, reader)
			}
		})
	}
}
