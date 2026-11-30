package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
)

type companyReviewQueueStub struct {
	CompanyRegistrationReviewRepository
	count int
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
