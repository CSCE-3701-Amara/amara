package database

import (
	"context"
	"crypto/hmac"
	"crypto/sha1" // TOTP uses HMAC-SHA1 per the existing authenticator contract.
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"testing"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/auth/application"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

func (m *managedTestMailbox) SendVerificationCode(_ context.Context, email, code string) error {
	m.email, m.credentialCode = email, code
	return m.sendErr
}

func TestInterviewerEnrollmentAfterBothActivationFlowsPostgres(t *testing.T) {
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
	mfa.ConfigureInterviewerEnrollment(repo)
	login, err := application.NewLoginService(repo, repo, mfa)
	if err != nil {
		t.Fatal(err)
	}
	const registrationSecret, password = "test association secret", "sample interviewer password"
	secretHash := sha256.Sum256([]byte(registrationSecret))
	var companyID, adminID string
	if err := pool.QueryRow(ctx, `INSERT INTO companies (id, legal_name, email, password_hash, salt, created_at, approved, registration_secret_hash)
		VALUES (gen_random_uuid(), 'Enrolling company', 'co@example.test', '', '', now(), true, $1) RETURNING id::text`, secretHash[:]).Scan(&companyID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO auth_system_administrators (email, password_hash, salt)
		VALUES ('setup@example.test', '', '') RETURNING id::text`).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	const adminToken = "verified-admin-session"
	if err := repo.CreateSession(ctx, ports.Session{AccountID: adminID, AccountType: domain.AccountTypeSystemAdmin,
		Token: adminToken, ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}

	for _, invited := range []bool{false, true} {
		t.Run(fmt.Sprintf("admin_invite=%t", invited), func(t *testing.T) {
			email := fmt.Sprintf("interviewer-%t@example.test", invited)
			var accountID string
			if invited {
				service, err := application.NewManagedCredentialService(repo, checker, mailbox)
				if err != nil {
					t.Fatal(err)
				}
				account, err := service.Create(ctx, adminID, adminToken, domain.ManagedAccountCreate{
					AccountType: domain.AccountTypeInterviewer, Name: "Invited interviewer", Email: email, CompanyID: companyID,
				})
				if err != nil {
					t.Fatal(err)
				}
				accountID = account.ID
				if err := service.Complete(ctx, mailbox.credentialCode, password); err != nil {
					t.Fatal(err)
				}
			} else {
				registration, err := application.NewRegistrationService(repo, checker, mailbox)
				if err != nil {
					t.Fatal(err)
				}
				account, err := registration.Register(ctx, domain.Registration{
					AccountType: domain.AccountTypeInterviewer, FirstName: "Standard", LastName: "Interviewer",
					Email: email, Password: password, CompanySecret: registrationSecret,
				})
				if err != nil {
					t.Fatal(err)
				}
				accountID = account.ID
				verification, err := application.NewVerificationService(repo)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := verification.Verify(ctx, email, mailbox.credentialCode); err != nil {
					t.Fatal(err)
				}
			}

			input := domain.Login{Email: email, Password: password}
			if session, err := login.Login(ctx, input); !errors.Is(err, domain.ErrEmailMFARequired) || session.Token != "" || mailbox.email != email {
				t.Fatalf("unenrolled login = %v", err)
			}
			if _, err := login.BeginInterviewerMFAEnrollment(ctx, input); !errors.Is(err, domain.ErrEmailMFARequired) || mailbox.email != email {
				t.Fatalf("send enrollment challenge = %v", err)
			}
			input.MFACode = mailbox.loginCode
			enrollment, err := login.BeginInterviewerMFAEnrollment(ctx, input)
			if err != nil || enrollment.ProvisioningURI == "" || enrollment.EnrollmentToken == "" {
				t.Fatalf("begin authenticator enrollment = %v", err)
			}
			if session, err := login.Login(ctx, input); !errors.Is(err, domain.ErrInvalidMFACode) || session.Token != "" {
				t.Fatalf("pre-session email code granted login: %v", err)
			}
			input.MFACode = interviewerTestTOTP(t, enrollment.ProvisioningURI)
			if err := mfa.ConfirmInterviewerMFAEnrollment(ctx, enrollment.EnrollmentToken, input.MFACode); err != nil {
				t.Fatal(err)
			}
			if err := mfa.ConfirmInterviewerMFAEnrollment(ctx, enrollment.EnrollmentToken, input.MFACode); !errors.Is(err, domain.ErrInvalidMFAEnrollmentProof) {
				t.Fatalf("reused interviewer proof: %v", err)
			}
			session, err := login.Login(ctx, input)
			if err != nil || session.Token == "" || session.AccountID != accountID || session.AccountType != domain.AccountTypeInterviewer {
				t.Fatalf("interviewer login after enrollment = %v", err)
			}
		})
	}
}

func interviewerTestTOTP(t *testing.T, provisioningURI string) string {
	t.Helper()
	uri, err := url.Parse(provisioningURI)
	if err != nil || uri.Scheme != "otpauth" {
		t.Fatalf("invalid authenticator URI format")
	}
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(uri.Query().Get("secret"))
	if err != nil {
		t.Fatal("invalid authenticator secret format")
	}
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(time.Now().Unix()/30))
	mac := hmac.New(sha1.New, secret)
	_, _ = mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 15
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", value%1000000)
}
