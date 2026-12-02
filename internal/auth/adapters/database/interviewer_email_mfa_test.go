package database

import (
	"context"
	"errors"
	"testing"
	"time"

	"golang.org/x/crypto/argon2"

	"github.com/CSCE-3701-Amara/amara/internal/auth/application"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/testutil"
)

type interviewerLoginMailbox struct {
	email, code string
	calls       int
}

func (m *interviewerLoginMailbox) SendLoginCode(_ context.Context, email, code string) error {
	m.email, m.code = email, code
	m.calls++
	return nil
}

func TestInterviewerEmailMFASignInPostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := t.Context()
	repo, err := NewRegistrationRepository(pool)
	if err != nil {
		t.Fatal(err)
	}
	var company string
	if err := pool.QueryRow(ctx, `INSERT INTO companies(id,legal_name,email,password_hash,salt,approved) VALUES(gen_random_uuid(),'Company','email-mfa-company@example.test','','',true) RETURNING id::text`).Scan(&company); err != nil {
		t.Fatal(err)
	}
	const password = "interviewer test password"
	salt := []byte("interviewer test salt")
	hash := argon2.IDKey([]byte(password), salt, 3, 64*1024, 1, 32)
	account, err := repo.CreateInterviewer(ctx, "Interviewer", "interviewer-mfa@example.test", hash, salt, company, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE interviewers SET account_status='active' WHERE id=$1::uuid`, account.ID); err != nil {
		t.Fatal(err)
	}
	mfa, err := application.NewMFAService(repo, [32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	mailbox := &interviewerLoginMailbox{}
	mfa.ConfigureEmailLogin(repo, mailbox)
	login, err := application.NewLoginService(repo, repo, mfa)
	if err != nil {
		t.Fatal(err)
	}
	input := domain.Login{Email: account.Email, Password: "wrong password"}
	if _, err := login.Login(ctx, input); !errors.Is(err, domain.ErrInvalidCredentials) || mailbox.calls != 0 {
		t.Fatalf("wrong password sent an MFA email: %v", err)
	}
	input.Password = password
	if session, err := login.Login(ctx, input); !errors.Is(err, domain.ErrEmailMFARequired) || session.Token != "" || mailbox.email != account.Email || len(mailbox.code) != 6 {
		t.Fatalf("interviewer did not request emailed MFA: %v", err)
	}
	code := mailbox.code
	if _, err := login.Login(ctx, input); !errors.Is(err, domain.ErrEmailMFARequired) || mailbox.calls != 1 {
		t.Fatalf("cooldown did not preserve the first emailed code: %v", err)
	}
	input.MFACode = "000000"
	if code == input.MFACode {
		input.MFACode = "111111"
	}
	if session, err := login.Login(ctx, input); !errors.Is(err, domain.ErrInvalidMFACode) || session.Token != "" {
		t.Fatalf("invalid email code created a session: %v", err)
	}
	input.MFACode = code
	session, err := login.Login(ctx, input)
	if err != nil || session.Token == "" || session.AccountType != domain.AccountTypeInterviewer {
		t.Fatalf("email MFA did not create an interviewer session: %v", err)
	}
	identity, err := repo.ValidateSession(ctx, session.Token)
	if err != nil || identity.CompanyID != company || identity.AccountID != account.ID {
		t.Fatalf("session lost company association: %v", err)
	}
	// A process restart must not allow a used code to be replayed.
	login, err = application.NewLoginService(repo, repo, mfa)
	if err != nil {
		t.Fatal(err)
	}
	if replay, err := login.Login(ctx, input); !errors.Is(err, domain.ErrInvalidMFACode) || replay.Token != "" {
		t.Fatalf("email MFA replay created a session: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE auth_interviewer_mfa_email_challenges SET expires_at=now()-interval '1 second',attempts_left=5 WHERE interviewer_id=$1::uuid`, account.ID); err != nil {
		t.Fatal(err)
	}
	if expired, err := login.Login(ctx, input); !errors.Is(err, domain.ErrInvalidMFACode) || expired.Token != "" {
		t.Fatalf("expired email MFA created a session: %v", err)
	}
}
