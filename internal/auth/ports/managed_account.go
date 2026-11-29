package ports

import (
	"context"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
)

type ManagedAccountReader interface {
	ListManagedAccounts(ctx context.Context, accountType domain.AccountType, search string, limit, offset int32) ([]domain.ManagedAccount, int64, error)
	GetManagedAccount(ctx context.Context, accountType domain.AccountType, id string) (domain.ManagedAccount, error)
}

type ManagedAccountRepository interface {
	ManagedAccountReader
	AdministerAccount(ctx context.Context, administratorID, sessionToken string, accountType domain.AccountType, accountID string, action domain.ManagedAccountAction, reason string) (domain.ManagedAccount, error)
}
