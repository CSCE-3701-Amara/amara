package ports

import (
	"context"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
)

type ManagedCredentialChallenge struct {
	Digest    [32]byte
	ExpiresAt time.Time
	Deliver   func(email string, activation bool) error
}

type AccountPassword struct {
	Hash []byte
	Salt []byte
}

type ManagedCredentialRepository interface {
	CreateManagedAccount(ctx context.Context, adminID, token string, input domain.ManagedAccountCreate, challenge ManagedCredentialChallenge) (domain.ManagedAccount, error)
	IssueManagedCredentialReset(ctx context.Context, adminID, token string, accountType domain.AccountType, accountID, reason string, challenge ManagedCredentialChallenge) (domain.ManagedAccount, error)
	RequestPasswordReset(ctx context.Context, email string, challenge ManagedCredentialChallenge) error
	HasManagedCredentialChallenge(ctx context.Context, digest [32]byte) (bool, error)
	CompleteManagedCredentialChallenge(ctx context.Context, digest [32]byte, passwordHash, salt []byte) error
}

type AuthenticatedPasswordRepository interface {
	GetAccountPassword(ctx context.Context, accountType domain.AccountType, accountID string) (AccountPassword, error)
	ChangeAccountPassword(ctx context.Context, accountType domain.AccountType, accountID string, current AccountPassword, passwordHash, salt []byte) error
}

type ManagedCredentialSender interface {
	SendManagedCredentialCode(ctx context.Context, email, code string, activation bool) error
}
