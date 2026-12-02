package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	authdomain "github.com/CSCE-3701-Amara/amara/internal/auth/domain"
)

func TestApplicationScorecardRequiresCompanyAndValidApplicationID(t *testing.T) {
	router := gin.New()
	NewOfferHandler(nil, sessionWithRole(authdomain.AccountTypeCandidate)).RegisterRoutes(router.Group("/v1"))
	request := httptest.NewRequest(http.MethodGet,
		"/v1/applications/00000000-0000-0000-0000-000000000001/scorecard", nil)
	request.AddCookie(&http.Cookie{Name: "amara_session", Value: "test-session"})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("candidate scorecard status = %d, want 403", response.Code)
	}

	router = gin.New()
	NewOfferHandler(nil, sessionWithRole(authdomain.AccountTypeCompany)).RegisterRoutes(router.Group("/v1"))
	request = httptest.NewRequest(http.MethodGet, "/v1/applications/not-a-uuid/scorecard", nil)
	request.AddCookie(&http.Cookie{Name: "amara_session", Value: "test-session"})
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid scorecard ID status = %d, want 400", response.Code)
	}
}
