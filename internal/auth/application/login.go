package application

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
)

const sessionLifetime = 24 * time.Hour
const (
	maxLoginAttempts       = 5
	loginAttemptWindow     = time.Minute
	maxConcurrentPasswords = 4
	maxTrackedLoginEmails  = 10000
)

type LoginService struct {
	credentials ports.CredentialRepository
	sessions    ports.SessionRepository
	mfa         *MFAService
	now         func() time.Time
	attempts    loginAttemptLimiter
	passwords   chan struct{}
}

func NewLoginService(credentials ports.CredentialRepository, sessions ports.SessionRepository, mfa *MFAService) (*LoginService, error) {
	if credentials == nil || sessions == nil || mfa == nil {
		return nil, errors.New("login dependencies must not be nil")
	}
	return &LoginService{
		credentials: credentials,
		sessions:    sessions,
		mfa:         mfa,
		now:         time.Now,
		passwords:   make(chan struct{}, maxConcurrentPasswords),
	}, nil
}

func (s *LoginService) Login(ctx context.Context, login domain.Login) (domain.Session, error) {
	credentials, err := s.verifyCredentials(ctx, login)
	if err != nil {
		return domain.Session{}, err
	}
	if err := s.mfa.verifyLogin(ctx, credentials.ID, credentials.AccountType, credentials.Email, login.MFACode); err != nil {
		return domain.Session{}, err
	}

	session, err := s.createSession(ctx, credentials)
	if err == nil {
		s.attempts.reset(strings.ToLower(strings.TrimSpace(login.Email)))
	}
	return session, err
}

func (s *LoginService) createSession(ctx context.Context, credentials ports.Credentials) (domain.Session, error) {
	expiresAt := s.now().UTC().Add(sessionLifetime)
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return domain.Session{}, fmt.Errorf("generate session token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(tokenBytes)
	if err := s.sessions.CreateSession(ctx, ports.Session{
		Token: token, AccountID: credentials.ID, AccountType: credentials.AccountType, ExpiresAt: expiresAt,
		AuthenticatedPasswordHash: credentials.PasswordHash,
	}); err != nil {
		return domain.Session{}, fmt.Errorf("create session: %w", err)
	}
	return domain.Session{
		Token: token, AccountID: credentials.ID, AccountType: credentials.AccountType,
		Email: credentials.Email, ExpiresAt: expiresAt.Format(time.RFC3339),
	}, nil
}

func (s *LoginService) verifyCredentials(ctx context.Context, login domain.Login) (ports.Credentials, error) {
	login.Email = strings.ToLower(strings.TrimSpace(login.Email))
	if login.Email == "" || login.Password == "" {
		return ports.Credentials{}, domain.ErrInvalidCredentials
	}
	if !s.attempts.allow(login.Email, s.now()) {
		return ports.Credentials{}, domain.ErrLoginRateLimited
	}
	select {
	case s.passwords <- struct{}{}:
	case <-ctx.Done():
		return ports.Credentials{}, ctx.Err()
	}
	defer func() { <-s.passwords }()
	credentials, err := s.credentials.FindCredentials(ctx, login.Email)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidCredentials) {
			return ports.Credentials{}, err
		}
		return ports.Credentials{}, fmt.Errorf("find login credentials: %w", err)
	}
	passwordValid := verifyPassword(login.Password, credentials.PasswordHash, credentials.Salt)
	if !passwordValid {
		return ports.Credentials{}, domain.ErrInvalidCredentials
	}
	if credentials.Banned {
		return ports.Credentials{}, domain.ErrAccountForbidden
	}
	if credentials.Deactivated || credentials.Status != "active" {
		return ports.Credentials{}, domain.ErrAccountInactive
	}
	if credentials.AccountType == domain.AccountTypeInterviewer && !credentials.CompanyApproved {
		return ports.Credentials{}, domain.ErrAccountForbidden
	}
	return credentials, nil
}

type loginAttempt struct {
	count       int
	windowStart time.Time
}

type loginAttemptLimiter struct {
	mu          sync.Mutex
	entries     map[string]loginAttempt
	lastCleanup time.Time
}

func (l *loginAttemptLimiter) allow(email string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.entries == nil {
		l.entries = make(map[string]loginAttempt)
	}
	if now.Sub(l.lastCleanup) >= loginAttemptWindow {
		for identity, entry := range l.entries {
			if now.Sub(entry.windowStart) >= loginAttemptWindow {
				delete(l.entries, identity)
			}
		}
		l.lastCleanup = now
	}
	attempt, ok := l.entries[email]
	if !ok && len(l.entries) >= maxTrackedLoginEmails && !l.evictOldestUnlocked() {
		// Every tracked identity is locked out; refuse rather than grow or
		// release a lock an attacker deliberately triggered.
		return false
	}
	if !ok || now.Sub(attempt.windowStart) >= loginAttemptWindow {
		l.entries[email] = loginAttempt{count: 1, windowStart: now}
		return true
	}
	if attempt.count >= maxLoginAttempts {
		return false
	}
	attempt.count++
	l.entries[email] = attempt
	return true
}

// evictOldestUnlocked frees capacity without letting a flood of unknown emails
// deny logins to everyone else. Locked identities are kept so that flooding the
// limiter cannot be used to lift a lock on a targeted account.
func (l *loginAttemptLimiter) evictOldestUnlocked() bool {
	victim, found := "", false
	var oldest time.Time
	for identity, entry := range l.entries {
		if entry.count < maxLoginAttempts && (!found || entry.windowStart.Before(oldest)) {
			victim, oldest, found = identity, entry.windowStart, true
		}
	}
	if found {
		delete(l.entries, victim)
	}
	return found
}

func (l *loginAttemptLimiter) reset(email string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, email)
}

func verifyPassword(password string, expected, salt []byte) bool {
	actual := argon2.IDKey([]byte(password), salt, 3, 64*1024, 1, 32)
	return len(actual) == len(expected) && subtle.ConstantTimeCompare(actual, expected) == 1
}
