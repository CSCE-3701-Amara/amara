package application

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
)

type interviewerEmailProbe struct{ calls int }

func (p *interviewerEmailProbe) ReserveEmailLoginCode(context.Context, domain.AccountType, string, []byte, time.Time, time.Time) (bool, error) {
	p.calls++
	return true, nil
}
func (p *interviewerEmailProbe) ConsumeEmailLoginCode(context.Context, domain.AccountType, string, []byte) (bool, error) {
	p.calls++
	return true, nil
}
func (p *interviewerEmailProbe) ReleaseEmailLoginCode(context.Context, domain.AccountType, string, []byte) error {
	p.calls++
	return nil
}
func (p *interviewerEmailProbe) SendLoginCode(context.Context, string, string) error {
	p.calls++
	return nil
}

func TestInterviewerEmailLoginCannotBypassEnabledAuthenticator(t *testing.T) {
	repo := &mfaRepository{}
	service := newMFAService(t, repo)
	if _, err := service.BeginEnrollment(t.Context(), "interviewer", domain.AccountTypeInterviewer, "interviewer@example.test"); err != nil {
		t.Fatal(err)
	}
	repo.record.Enabled = true
	secret, err := service.decrypt(repo.record.Secret)
	if err != nil {
		t.Fatal(err)
	}
	probe := &interviewerEmailProbe{}
	service.ConfigureEmailLogin(probe, probe)
	invalid := "000000"
	for number := 1; verifyTOTP(secret, invalid, service.now()); number++ {
		invalid = fmt.Sprintf("%06d", number)
	}
	for _, code := range []string{"", invalid} {
		if err := service.verifyLogin(t.Context(), "interviewer", domain.AccountTypeInterviewer, "interviewer@example.test", code); !errors.Is(err, domain.ErrInvalidMFACode) {
			t.Fatalf("authenticator login error=%v", err)
		}
	}
	valid := generateTOTP(secret, service.now().Unix()/30)
	if err := service.verifyLogin(t.Context(), "interviewer", domain.AccountTypeInterviewer, "interviewer@example.test", valid); err != nil {
		t.Fatal(err)
	}
	if probe.calls != 0 {
		t.Fatal("enabled authenticator allowed email MFA fallback")
	}
}
