package application

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"golang.org/x/crypto/argon2"
)

type SystemAdminProvisioner interface {
	ProvisionSystemAdmin(ctx context.Context, email string, passwordHash, salt []byte) (string, error)
}

func ProvisionSystemAdmin(ctx context.Context, repository SystemAdminProvisioner, checker ports.PasswordCompromiseChecker, email, password string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if err := domain.ValidateSystemAdminEmail(email); err != nil {
		return "", err
	}
	if err := domain.ValidateNewPassword(password); err != nil {
		return "", err
	}
	compromised, err := checker.IsCompromised(ctx, password)
	if err != nil {
		return "", fmt.Errorf("check administrator password: %w", err)
	}
	if compromised {
		return "", fmt.Errorf("%w: password has appeared in a data breach", domain.ErrInvalidRegistration)
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate administrator password salt: %w", err)
	}
	return repository.ProvisionSystemAdmin(ctx, email, argon2.IDKey([]byte(password), salt, 3, 64*1024, 1, 32), salt)
}
