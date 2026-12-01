package application

import (
	"context"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
)

func (s *LoginService) OAuthSession(ctx context.Context, candidateID, code string) (domain.Session, error) {
	const accountType = domain.AccountTypeCandidate
	// Keep the OTP attempt limit bound to the candidate across provider flows.
	if code != "" && !s.attempts.allow("oauth:"+candidateID, s.now()) {
		return domain.Session{}, domain.ErrLoginRateLimited
	}
	if code == "" {
		enabled, err := s.mfa.Status(ctx, candidateID, accountType)
		if err != nil {
			return domain.Session{}, err
		}
		if enabled {
			return domain.Session{}, domain.ErrMFARequired
		}
	}
	if err := s.mfa.VerifyLoginCode(ctx, candidateID, accountType, code); err != nil {
		if code == "" && err == domain.ErrInvalidMFACode {
			return domain.Session{}, domain.ErrMFARequired
		}
		return domain.Session{}, err
	}
	session, err := s.createSession(ctx, ports.Credentials{ID: candidateID, AccountType: accountType})
	if err == nil && code != "" {
		s.attempts.reset("oauth:" + candidateID)
	}
	return session, err
}

// OAuthFlowLifetime bounds the authorizing redirect and any MFA prompt.
const OAuthFlowLifetime = 5 * time.Minute
