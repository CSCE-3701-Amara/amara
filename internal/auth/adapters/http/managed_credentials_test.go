package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/auth/application"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/gin-gonic/gin"
)

type passwordResetTestRepository struct {
	sentTo map[string]bool
}

func (r passwordResetTestRepository) CreateManagedAccount(context.Context, string, string, domain.ManagedAccountCreate, ports.ManagedCredentialChallenge) (domain.ManagedAccount, error) {
	return domain.ManagedAccount{}, errors.New("not implemented")
}

func (r passwordResetTestRepository) IssueManagedCredentialReset(context.Context, string, string, domain.AccountType, string, string, ports.ManagedCredentialChallenge) (domain.ManagedAccount, error) {
	return domain.ManagedAccount{}, errors.New("not implemented")
}

func (r passwordResetTestRepository) RequestPasswordReset(_ context.Context, email string, challenge ports.ManagedCredentialChallenge) error {
	if !r.sentTo[email] {
		return nil
	}
	return challenge.Deliver(email, false)
}

func (passwordResetTestRepository) HasManagedCredentialChallenge(context.Context, [32]byte) (bool, error) {
	return false, nil
}

func (passwordResetTestRepository) CompleteManagedCredentialChallenge(context.Context, [32]byte, []byte, []byte) error {
	return nil
}

type passwordResetTestSender struct {
	err error
}

func (s passwordResetTestSender) SendManagedCredentialCode(context.Context, string, string, bool) error {
	return s.err
}

func (passwordResetTestSender) SendLoginCode(context.Context, string, string) error {
	return nil
}

type passwordResetTestChecker struct{}

func (passwordResetTestChecker) IsCompromised(context.Context, string) (bool, error) {
	return false, nil
}

func TestPasswordResetRequestDoesNotDiscloseAccountOrDeliveryState(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service, err := application.NewManagedCredentialService(
		passwordResetTestRepository{sentTo: map[string]bool{"known@example.com": true}},
		passwordResetTestChecker{},
		passwordResetTestSender{},
	)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	RegisterManagedCredentialRoutes(router.Group("/v1"), nil, service)

	var firstResponse string
	for i, email := range []string{"known@example.com", "missing@example.com"} {
		request := httptest.NewRequest(http.MethodPost, "/v1/auth/password-reset-requests",
			strings.NewReader(`{"email":"`+email+`"}`))
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusAccepted {
			t.Fatalf("email %q status = %d, want %d", email, recorder.Code, http.StatusAccepted)
		}
		if i == 0 {
			firstResponse = recorder.Body.String()
		} else if recorder.Body.String() != firstResponse {
			t.Fatalf("account existence changed response: %q != %q", recorder.Body.String(), firstResponse)
		}
	}

	serviceWithDeliveryFailure, err := application.NewManagedCredentialService(
		passwordResetTestRepository{sentTo: map[string]bool{"known@example.com": true}},
		passwordResetTestChecker{},
		passwordResetTestSender{err: errors.New("mail relay unavailable")},
	)
	if err != nil {
		t.Fatal(err)
	}
	router = gin.New()
	RegisterManagedCredentialRoutes(router.Group("/v1"), nil, serviceWithDeliveryFailure)
	request := httptest.NewRequest(http.MethodPost, "/v1/auth/password-reset-requests",
		strings.NewReader(`{"email":"known@example.com"}`))
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusAccepted || recorder.Body.String() != firstResponse {
		t.Fatalf("delivery failure disclosed account state: status=%d body=%q", recorder.Code, recorder.Body.String())
	}
}
