package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"golang.org/x/crypto/argon2"
)

const managedCredentialCodeLifetime = 30 * time.Minute

type ManagedCredentialService struct {
	repository         ports.ManagedCredentialRepository
	passwordRepository ports.AuthenticatedPasswordRepository
	checker            ports.PasswordCompromiseChecker
	sender             ports.ManagedCredentialSender
	now                func() time.Time
	passwords          chan struct{}
}

func NewManagedCredentialService(repository ports.ManagedCredentialRepository, checker ports.PasswordCompromiseChecker, sender ports.ManagedCredentialSender) (*ManagedCredentialService, error) {
	if repository == nil || checker == nil || sender == nil {
		return nil, errors.New("managed credential dependencies must not be nil")
	}
	passwordRepository, _ := repository.(ports.AuthenticatedPasswordRepository)
	return &ManagedCredentialService{
		repository: repository, passwordRepository: passwordRepository, checker: checker,
		sender: sender, now: time.Now, passwords: make(chan struct{}, maxConcurrentPasswords),
	}, nil
}

func (s *ManagedCredentialService) Create(ctx context.Context, adminID, token string, input domain.ManagedAccountCreate) (domain.ManagedAccount, error) {
	input = input.Normalized()
	if err := input.Validate(); err != nil {
		return domain.ManagedAccount{}, err
	}
	challenge, err := s.newChallenge(ctx)
	if err != nil {
		return domain.ManagedAccount{}, err
	}
	return s.repository.CreateManagedAccount(ctx, adminID, token, input, challenge)
}

func (s *ManagedCredentialService) Reset(ctx context.Context, adminID, token string, accountType domain.AccountType, id, reason string) (domain.ManagedAccount, error) {
	challenge, err := s.newChallenge(ctx)
	if err != nil {
		return domain.ManagedAccount{}, err
	}
	return s.repository.IssueManagedCredentialReset(ctx, adminID, token, accountType, id, reason, challenge)
}

func (s *ManagedCredentialService) RequestPasswordReset(ctx context.Context, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || len(email) > 254 || strings.ContainsAny(email, " \r\n") {
		return nil
	}
	challenge, err := s.newChallenge(ctx)
	if err != nil {
		return err
	}
	return s.repository.RequestPasswordReset(ctx, email, challenge)
}

func (s *ManagedCredentialService) newChallenge(ctx context.Context) (ports.ManagedCredentialChallenge, error) {
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return ports.ManagedCredentialChallenge{}, fmt.Errorf("generate credential code: %w", err)
	}
	code := hex.EncodeToString(random)
	return ports.ManagedCredentialChallenge{
		Digest: sha256.Sum256(random), ExpiresAt: s.now().UTC().Add(managedCredentialCodeLifetime),
		Deliver: func(email string, activation bool) error {
			if err := s.sender.SendManagedCredentialCode(ctx, email, code, activation); err != nil {
				return fmt.Errorf("%w: %v", domain.ErrCredentialDelivery, err)
			}
			return nil
		},
	}, nil
}

func (s *ManagedCredentialService) Complete(ctx context.Context, code, password string) error {
	decoded, err := hex.DecodeString(code)
	if err != nil || len(decoded) != 32 {
		return domain.ErrInvalidCredentialCode
	}
	digest := sha256.Sum256(decoded)
	exists, err := s.repository.HasManagedCredentialChallenge(ctx, digest)
	if err != nil {
		return err
	}
	if !exists {
		return domain.ErrInvalidCredentialCode
	}
	if err := domain.ValidateNewPassword(password); err != nil {
		return err
	}
	select {
	case s.passwords <- struct{}{}:
		defer func() { <-s.passwords }()
	case <-ctx.Done():
		return ctx.Err()
	}
	compromised, err := s.checker.IsCompromised(ctx, password)
	if err != nil {
		return fmt.Errorf("check chosen password: %w", err)
	}
	if compromised {
		return fmt.Errorf("%w: password has appeared in a data breach", domain.ErrInvalidRegistration)
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return fmt.Errorf("generate password salt: %w", err)
	}
	return s.repository.CompleteManagedCredentialChallenge(ctx, digest, argon2.IDKey([]byte(password), salt, 3, 64*1024, 1, 32), salt)
}

func (s *ManagedCredentialService) ChangePassword(ctx context.Context, accountType domain.AccountType, accountID, currentPassword, newPassword string) error {
	if s.passwordRepository == nil {
		return errors.New("authenticated password change is unavailable")
	}
	if err := domain.ValidateNewPassword(newPassword); err != nil {
		return err
	}
	if currentPassword == "" || utf8.RuneCountInString(currentPassword) > 128 {
		return domain.ErrCurrentPassword
	}
	select {
	case s.passwords <- struct{}{}:
		defer func() { <-s.passwords }()
	case <-ctx.Done():
		return ctx.Err()
	}
	current, err := s.passwordRepository.GetAccountPassword(ctx, accountType, accountID)
	if err != nil {
		return err
	}
	actual := argon2.IDKey([]byte(currentPassword), current.Salt, 3, 64*1024, 1, 32)
	if len(actual) != len(current.Hash) || subtle.ConstantTimeCompare(actual, current.Hash) != 1 {
		return domain.ErrCurrentPassword
	}
	compromised, err := s.checker.IsCompromised(ctx, newPassword)
	if err != nil {
		return fmt.Errorf("check chosen password: %w", err)
	}
	if compromised {
		return fmt.Errorf("%w: password has appeared in a data breach", domain.ErrInvalidRegistration)
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return fmt.Errorf("generate password salt: %w", err)
	}
	passwordHash := argon2.IDKey([]byte(newPassword), salt, 3, 64*1024, 1, 32)
	return s.passwordRepository.ChangeAccountPassword(ctx, accountType, accountID, current, passwordHash, salt)
}
