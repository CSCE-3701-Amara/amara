package application

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
)

type EmailLoginChallengeRepository interface {
	ReserveEmailLoginCode(context.Context, domain.AccountType, string, []byte, time.Time, time.Time) (bool, error)
	ReleaseEmailLoginCode(context.Context, domain.AccountType, string, []byte) error
	ConsumeEmailLoginCode(context.Context, domain.AccountType, string, []byte) (bool, error)
}

type LoginCodeSender interface {
	SendLoginCode(context.Context, string, string) error
}

type emailLoginMFA struct {
	repository EmailLoginChallengeRepository
	sender     LoginCodeSender
}

// ConfigureEmailLogin enables email MFA for administrators, companies, and interviewers without TOTP.
func (s *MFAService) ConfigureEmailLogin(repository EmailLoginChallengeRepository, sender LoginCodeSender) {
	s.emailLogin = &emailLoginMFA{repository: repository, sender: sender}
}

var emailLoginCode = regexp.MustCompile(`^[0-9]{6}$`)

func (s *MFAService) verifyLogin(ctx context.Context, accountID string, accountType domain.AccountType, email, code string) error {
	err := s.VerifyLoginCode(ctx, accountID, accountType, code)
	if (accountType != domain.AccountTypeCompany && accountType != domain.AccountTypeSystemAdmin && accountType != domain.AccountTypeInterviewer) || !errors.Is(err, domain.ErrMFARequired) {
		return err
	}
	return s.verifyEmailChallenge(ctx, accountID, accountType, email, code)
}

func (s *MFAService) verifyEmailChallenge(ctx context.Context, accountID string, accountType domain.AccountType, email, code string) error {
	if s.emailLogin == nil {
		return domain.ErrMFARequired
	}
	code = strings.TrimSpace(code)
	if code != "" {
		if !emailLoginCode.MatchString(code) {
			return domain.ErrInvalidMFACode
		}
		ok, err := s.emailLogin.repository.ConsumeEmailLoginCode(ctx, accountType, accountID, s.loginCodeMAC(accountType, accountID, code))
		if err != nil {
			return fmt.Errorf("verify email sign-in code: %w", err)
		}
		if !ok {
			return domain.ErrInvalidMFACode
		}
		return nil
	}

	number, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return fmt.Errorf("generate email sign-in code: %w", err)
	}
	code = fmt.Sprintf("%06d", number.Int64())
	now := s.now()
	mac := s.loginCodeMAC(accountType, accountID, code)
	reserved, err := s.emailLogin.repository.ReserveEmailLoginCode(ctx, accountType, accountID, mac, now.Add(10*time.Minute), now.Add(time.Minute))
	if err != nil {
		return fmt.Errorf("reserve email sign-in code: %w", err)
	}
	if reserved {
		if err := s.emailLogin.sender.SendLoginCode(ctx, email, code); err != nil {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
			defer cancel()
			releaseErr := s.emailLogin.repository.ReleaseEmailLoginCode(cleanup, accountType, accountID, mac)
			return fmt.Errorf("send email sign-in code: %w", errors.Join(err, releaseErr))
		}
	}
	return domain.ErrEmailMFARequired
}

func (s *MFAService) loginCodeMAC(accountType domain.AccountType, accountID, code string) []byte {
	mac := hmac.New(sha256.New, s.key[:])
	_, _ = mac.Write([]byte(string(accountType) + "-email-mfa:" + accountID + ":" + code))
	return mac.Sum(nil)
}
