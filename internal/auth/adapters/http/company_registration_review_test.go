package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
)

type companyReviewQueueStub struct {
	CompanyRegistrationReviewRepository
	count int
}

type companyReviewDecisionStub struct {
	CompanyRegistrationReviewRepository
	decisions []domain.CompanyRegistrationDecision
}

func (s *companyReviewDecisionStub) ReviewCompanyRegistration(_ context.Context, _, _ string, decision domain.CompanyRegistrationDecision) (domain.CompanyRegistrationReview, error) {
	s.decisions = append(s.decisions, decision)
	return domain.CompanyRegistrationReview{Status: domain.CompanyRegistrationApproved, RequesterIdentityVerified: decision.RequesterIdentityVerified}, nil
}

func TestCompanyRegistrationApprovalRequiresOnlyIdentityConfirmation(t *testing.T) {
	for _, test := range []struct {
		name     string
		decision domain.CompanyRegistrationDecision
		want     int
	}{
		{"identity only", domain.CompanyRegistrationDecision{Decision: "approve", RequesterIdentityVerified: true}, http.StatusOK},
		{"identity not confirmed", domain.CompanyRegistrationDecision{Decision: "approve"}, http.StatusUnprocessableEntity},
		{"evidence without identity", domain.CompanyRegistrationDecision{Decision: "approve", Reason: "Verified", VerificationSource: "Registry", VerificationReference: "123", RequesterIdentityMethod: "Callback"}, http.StatusUnprocessableEntity},
		{"optional evidence", domain.CompanyRegistrationDecision{Decision: "approve", RequesterIdentityVerified: true, VerificationSource: "Registry", VerificationReference: "123", RequesterIdentityMethod: "Callback"}, http.StatusOK},
		{"long source", domain.CompanyRegistrationDecision{Decision: "approve", RequesterIdentityVerified: true, VerificationSource: strings.Repeat("a", 301)}, http.StatusUnprocessableEntity},
		{"long reference", domain.CompanyRegistrationDecision{Decision: "approve", RequesterIdentityVerified: true, VerificationReference: strings.Repeat("a", 1001)}, http.StatusUnprocessableEntity},
		{"long method", domain.CompanyRegistrationDecision{Decision: "approve", RequesterIdentityVerified: true, RequesterIdentityMethod: strings.Repeat("a", 301)}, http.StatusUnprocessableEntity},
		{"invalid evidence", domain.CompanyRegistrationDecision{Decision: "approve", RequesterIdentityVerified: true, VerificationSource: "bad\x00source"}, http.StatusUnprocessableEntity},
		{"rejection needs reason", domain.CompanyRegistrationDecision{Decision: "reject"}, http.StatusUnprocessableEntity},
		{"more information needs reason", domain.CompanyRegistrationDecision{Decision: "request_more_info", Reason: "   "}, http.StatusUnprocessableEntity},
		{"rejection with reason", domain.CompanyRegistrationDecision{Decision: "reject", Reason: "Details could not be verified."}, http.StatusOK},
		{"more information with reason", domain.CompanyRegistrationDecision{Decision: "request_more_info", Reason: "Please send a certificate."}, http.StatusOK},
	} {
		t.Run(test.name, func(t *testing.T) {
			repository := &companyReviewDecisionStub{}
			validator := sessionValidatorFunc(func(context.Context, string) (ports.Identity, error) {
				return ports.Identity{AccountType: "system_admin"}, nil
			})
			router := gin.New()
			NewCompanyRegistrationReviewHandler(repository, validator).RegisterRoutes(router.Group("/v1"))
			body, err := json.Marshal(test.decision)
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodPost, "/v1/admin/company-registration-requests/421ffa4d-c9ec-4af2-a7e5-9b74f1b75121/review", strings.NewReader(string(body)))
			request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "admin"})
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.want {
				t.Fatalf("status=%d, want %d: %s", response.Code, test.want, response.Body.String())
			}
			if test.want != http.StatusOK {
				if len(repository.decisions) != 0 {
					t.Fatal("invalid decision reached repository")
				}
				return
			}
			if len(repository.decisions) != 1 {
				t.Fatal("expected one recorded decision")
			}
			if test.decision.Decision == "approve" && repository.decisions[0].Reason != "Requester identity verified." {
				t.Fatalf("missing default approval reason: %+v", repository.decisions[0])
			}
		})
	}
}

func (s *companyReviewQueueStub) ListCompanyRegistrationReviews(_ context.Context, status string, limit int32, offset int64) (domain.CompanyRegistrationPage, error) {
	s.count++
	return domain.CompanyRegistrationPage{
		Data:       []domain.CompanyRegistrationReview{{Status: status}},
		Pagination: domain.CompanyRegistrationPagination{Limit: limit, Offset: offset, Total: 1},
	}, nil
}

func TestCompanyRegistrationReviewQueueRequiresSystemAdmin(t *testing.T) {
	repository := &companyReviewQueueStub{}
	validator := sessionValidatorFunc(func(_ context.Context, token string) (ports.Identity, error) {
		switch token {
		case "admin":
			return ports.Identity{AccountType: "system_admin"}, nil
		case "company":
			return ports.Identity{AccountType: domain.AccountTypeCompany}, nil
		default:
			return ports.Identity{}, domain.ErrInvalidSession
		}
	})
	handler := NewCompanyRegistrationReviewHandler(repository, validator)
	router := gin.New()
	handler.RegisterRoutes(router.Group("/v1"))
	for _, test := range []struct {
		token string
		query string
		want  int
	}{
		{"", "", http.StatusUnauthorized},
		{"company", "", http.StatusForbidden},
		{"admin", "?status=unknown", http.StatusBadRequest},
		{"admin", "?limit=101", http.StatusBadRequest},
		{"admin", "?offset=-1", http.StatusBadRequest},
		{"admin", "", http.StatusOK},
	} {
		request := httptest.NewRequest(http.MethodGet, "/v1/admin/company-registration-requests"+test.query, nil)
		if test.token != "" {
			request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: test.token})
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != test.want {
			t.Errorf("token=%q query=%q got status %d, want %d", test.token, test.query, response.Code, test.want)
		}
	}
	if repository.count != 1 {
		t.Errorf("list called %d times, want 1", repository.count)
	}
}
