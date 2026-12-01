package database

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/auth/application"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

type managedTestPasswordChecker struct{}

func (managedTestPasswordChecker) IsCompromised(context.Context, string) (bool, error) {
	return false, nil
}

type managedTestMailbox struct {
	email, loginCode, credentialCode string
	activation                       bool
	sendErr                          error
}

func (m *managedTestMailbox) SendLoginCode(_ context.Context, email, code string) error {
	m.email, m.loginCode = email, code
	return m.sendErr
}

func (m *managedTestMailbox) SendManagedCredentialCode(_ context.Context, email, code string, activation bool) error {
	m.email, m.credentialCode, m.activation = email, code, activation
	return m.sendErr
}

func TestSystemAdminLoginAndManagedCredentialsPostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	repo, err := NewRegistrationRepository(pool)
	if err != nil {
		t.Fatal(err)
	}
	checker := managedTestPasswordChecker{}
	mailbox := &managedTestMailbox{}
	mfa, err := application.NewMFAService(repo, [32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	mfa.ConfigureEmailLogin(repo, mailbox)
	login, err := application.NewLoginService(repo, repo, mfa)
	if err != nil {
		t.Fatal(err)
	}
	const adminEmail, adminPassword = "ops@example.test", "sample operator password"
	adminID, err := application.ProvisionSystemAdmin(ctx, repo, checker, adminEmail, adminPassword)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := application.ProvisionSystemAdmin(ctx, repo, checker, "OPS@example.test", adminPassword); !errors.Is(err, domain.ErrEmailAlreadyExists) {
		t.Fatalf("duplicate admin provisioning = %v", err)
	}
	adminInput := domain.Login{Email: adminEmail, Password: adminPassword}
	if _, err := login.Login(ctx, adminInput); !errors.Is(err, domain.ErrEmailMFARequired) || mailbox.email != adminEmail || len(mailbox.loginCode) != 6 {
		t.Fatalf("admin login without email MFA = %v", err)
	}
	adminInput.MFACode = mailbox.loginCode
	admin, err := login.Login(ctx, adminInput)
	if err != nil || admin.AccountID != adminID || admin.AccountType != domain.AccountTypeSystemAdmin || admin.Token == "" {
		t.Fatalf("admin login after MFA failed: %v", err)
	}
	if _, err := login.Login(ctx, adminInput); !errors.Is(err, domain.ErrInvalidMFACode) {
		t.Fatalf("admin MFA code replay = %v", err)
	}

	service, err := application.NewManagedCredentialService(repo, checker, mailbox)
	if err != nil {
		t.Fatal(err)
	}
	input := domain.ManagedAccountCreate{AccountType: domain.AccountTypeCompany, Name: "Direct provisioning fixture", Email: "direct@example.test"}
	mailbox.sendErr = errors.New("fixture email failure")
	if _, err := service.Create(ctx, admin.AccountID, admin.Token, input); !errors.Is(err, domain.ErrCredentialDelivery) {
		t.Fatalf("creation with failed email delivery = %v", err)
	}
	mailbox.sendErr = nil
	account, err := service.Create(ctx, admin.AccountID, admin.Token, input)
	if err != nil || account.Approved == nil || *account.Approved || account.AccountStatus == nil || *account.AccountStatus != "pending_verification" || mailbox.email != input.Email || !mailbox.activation {
		t.Fatalf("direct company did not await emailed activation: %v", err)
	}
	activationCode := mailbox.credentialCode
	const initialPassword, finalPassword = "initial recipient password", "replacement recipient password"
	if err := service.Complete(ctx, activationCode, initialPassword); err != nil {
		t.Fatal(err)
	}
	if err := service.Complete(ctx, activationCode, initialPassword); !errors.Is(err, domain.ErrInvalidCredentialCode) {
		t.Fatalf("activation code replay = %v", err)
	}
	active, err := repo.GetManagedAccount(ctx, domain.AccountTypeCompany, account.ID)
	if err != nil || active.Approved == nil || !*active.Approved {
		t.Fatalf("email did not activate company: %v", err)
	}

	companyInput := domain.Login{Email: input.Email, Password: initialPassword}
	if _, err := login.Login(ctx, companyInput); !errors.Is(err, domain.ErrEmailMFARequired) {
		t.Fatalf("company login permitted without MFA: %v", err)
	}
	companyInput.MFACode = mailbox.loginCode
	companySession, err := login.Login(ctx, companyInput)
	if err != nil {
		t.Fatal(err)
	}

	beforeReset, err := repo.FindCredentials(ctx, input.Email)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Reset(ctx, admin.AccountID, admin.Token, domain.AccountTypeCompany, account.ID, "Requested by company"); err != nil || mailbox.activation || mailbox.email != input.Email {
		t.Fatalf("issue verified reset: %v", err)
	}
	if _, err := repo.ValidateSession(ctx, companySession.Token); err != nil {
		t.Fatalf("reset initiation revoked session before verification: %v", err)
	}
	if err := service.Complete(ctx, mailbox.credentialCode, finalPassword); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ValidateSession(ctx, companySession.Token); !errors.Is(err, domain.ErrInvalidSession) {
		t.Fatalf("old session was not revoked by verified reset: %v", err)
	}
	if err := repo.CreateSession(ctx, ports.Session{
		AccountID: account.ID, AccountType: domain.AccountTypeCompany, Token: "stale-login",
		ExpiresAt: time.Now().Add(time.Hour), AuthenticatedPasswordHash: beforeReset.PasswordHash,
	}); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("login using concurrently reset credential issued session: %v", err)
	}
	if _, err := login.Login(ctx, domain.Login{Email: input.Email, Password: initialPassword}); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("old password after reset = %v", err)
	}

	currentCredentials, err := repo.FindCredentials(ctx, input.Email)
	if err != nil {
		t.Fatal(err)
	}
	selfServeSession := ports.Session{
		AccountID: account.ID, AccountType: domain.AccountTypeCompany, Token: "self-serve-session",
		ExpiresAt: time.Now().Add(time.Hour), AuthenticatedPasswordHash: currentCredentials.PasswordHash,
	}
	if err := repo.CreateSession(ctx, selfServeSession); err != nil {
		t.Fatal(err)
	}
	if err := service.RequestPasswordReset(ctx, input.Email); err != nil || mailbox.email != input.Email || mailbox.activation {
		t.Fatalf("self-serve reset request failed: %v", err)
	}
	selfServeCode := mailbox.credentialCode
	if err := service.RequestPasswordReset(ctx, input.Email); err != nil || mailbox.credentialCode != selfServeCode {
		t.Fatalf("reset cooldown issued a second code: %v", err)
	}
	if err := service.RequestPasswordReset(ctx, "missing@example.test"); err != nil || mailbox.credentialCode != selfServeCode {
		t.Fatalf("unknown-account request changed the issued code: %v", err)
	}
	const selfServePassword = "self service replacement"
	if err := service.Complete(ctx, selfServeCode, selfServePassword); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ValidateSession(ctx, selfServeSession.Token); !errors.Is(err, domain.ErrInvalidSession) {
		t.Fatalf("self-serve reset did not revoke the existing session: %v", err)
	}
	if _, err := login.Login(ctx, domain.Login{Email: input.Email, Password: finalPassword}); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatalf("old password after self-serve reset = %v", err)
	}

	if err := service.RequestPasswordReset(ctx, adminEmail); err != nil || mailbox.email != adminEmail || mailbox.activation {
		t.Fatalf("administrator self-serve reset request failed: %v", err)
	}
	adminResetCode := mailbox.credentialCode
	const adminReplacementPassword = "replacement operator password"
	if err := service.Complete(ctx, adminResetCode, adminReplacementPassword); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ValidateSession(ctx, admin.Token); !errors.Is(err, domain.ErrInvalidSession) {
		t.Fatalf("administrator reset did not revoke the existing session: %v", err)
	}
	adminLogin := domain.Login{Email: adminEmail, Password: adminReplacementPassword}
	if _, err := login.Login(ctx, adminLogin); !errors.Is(err, domain.ErrEmailMFARequired) {
		t.Fatalf("administrator MFA was not preserved after reset: %v", err)
	}
}
