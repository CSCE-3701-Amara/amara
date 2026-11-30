package http

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	authdomain "github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	authports "github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/CSCE-3701-Amara/amara/internal/job/application"
)

type postingReportSessionValidator struct{}

func (postingReportSessionValidator) ValidateSession(_ context.Context, token string) (authports.Identity, error) {
	switch token {
	case "admin":
		return authports.Identity{AccountID: "admin-id", AccountType: authdomain.AccountTypeSystemAdmin}, nil
	case "company":
		return authports.Identity{AccountID: "company-id", AccountType: authdomain.AccountTypeCompany}, nil
	default:
		return authports.Identity{}, authdomain.ErrInvalidSession
	}
}

type postingReportStore struct {
	calls  int
	counts map[string]int64
	err    error
}

func (s *postingReportStore) CountByStatus(context.Context) (map[string]int64, error) {
	s.calls++
	return s.counts, s.err
}

func TestPostingReportHTTP(t *testing.T) {
	for _, tc := range []struct {
		name, session, wantError string
		wantStatus, wantCalls    int
		reportError              error
	}{
		{name: "anonymous", wantStatus: http.StatusUnauthorized, wantError: "authentication_required"},
		{name: "invalid session", session: "expired", wantStatus: http.StatusUnauthorized, wantError: "authentication_required"},
		{name: "non-admin", session: "company", wantStatus: http.StatusForbidden, wantError: "forbidden"},
		{name: "admin", session: "admin", wantStatus: http.StatusOK, wantCalls: 1},
		{name: "aggregate failed", session: "admin", wantStatus: http.StatusInternalServerError, wantCalls: 1, reportError: errors.New("database unavailable"), wantError: "posting_report_unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &postingReportStore{counts: map[string]int64{"published": 3}, err: tc.reportError}
			router := gin.New()
			handler := NewPostingReportHandler(application.NewPostingReport(store), authhttp.SystemAdminAuth(postingReportSessionValidator{}))
			handler.RegisterRoutes(router.Group("/v1"))

			request := httptest.NewRequest(http.MethodGet, "/v1/admin/reports/job-postings", nil)
			if tc.session != "" {
				request.AddCookie(&http.Cookie{Name: "amara_session", Value: tc.session})
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != tc.wantStatus || store.calls != tc.wantCalls {
				t.Fatalf("status = %d, report calls = %d, body = %s", response.Code, store.calls, response.Body)
			}

			var body struct {
				CountsByStatus map[string]int64 `json:"countsByStatus"`
				Code           string           `json:"code"`
				Error          struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if tc.wantError != "" {
				if (body.Code != tc.wantError && body.Error.Code != tc.wantError) || body.CountsByStatus != nil {
					t.Fatalf("unexpected error payload: %s", response.Body)
				}
				return
			}
			want := map[string]int64{"draft": 0, "published": 3, "archived": 0}
			if !maps.Equal(body.CountsByStatus, want) || response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("unexpected report response: %v, %s", response.Header(), response.Body)
			}
		})
	}
}
