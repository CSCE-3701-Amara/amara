package database

import (
	"context"
	"errors"
	"fmt"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/jackc/pgx/v5"
)

const managedAccountColumns = `id::text, name, email, account_status, company_id::text,
    approved, banned, ban_reason, deactivated_at, deleted_at`

func managedAccountSource(accountType domain.AccountType) (string, error) {
	switch accountType {
	case domain.AccountTypeCandidate:
		return `(SELECT id, name, email, account_status, NULL::uuid AS company_id,
            NULL::boolean AS approved, COALESCE(banned, FALSE) AS banned, ban_reason, deactivated_at, deleted_at
            FROM candidates) AS accounts`, nil
	case domain.AccountTypeInterviewer:
		return `(SELECT id, name, email, account_status, company_id,
            NULL::boolean AS approved, banned, ban_reason, deactivated_at, deleted_at
            FROM interviewers) AS accounts`, nil
	case domain.AccountTypeCompany:
		return `(SELECT id, legal_name AS name, email,
            CASE WHEN approved THEN 'active'
                WHEN EXISTS (SELECT 1 FROM auth_managed_credential_challenges cc
                    WHERE cc.account_type = 'company' AND cc.account_id = companies.id AND cc.purpose = 'activate')
                THEN 'pending_verification' ELSE 'pending_review' END AS account_status,
            NULL::uuid AS company_id, approved, COALESCE(banned, FALSE) AS banned, ban_reason, deactivated_at, deleted_at
            FROM companies) AS accounts`, nil
	default:
		return "", domain.ErrManagedAccountNotFound
	}
}

func (r *RegistrationRepository) ListManagedAccounts(ctx context.Context, accountType domain.AccountType, search string, limit, offset int32) ([]domain.ManagedAccount, int64, error) {
	source, err := managedAccountSource(accountType)
	if err != nil {
		return nil, 0, err
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, 0, fmt.Errorf("begin managed account list: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const filter = ` WHERE strpos(lower(name), lower($1)) > 0 OR strpos(lower(email), lower($1)) > 0`
	var total int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+source+filter, search).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count managed accounts: %w", err)
	}
	rows, err := tx.Query(ctx, `SELECT `+managedAccountColumns+` FROM `+source+filter+` ORDER BY id LIMIT $2 OFFSET $3`, search, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list managed accounts: %w", err)
	}
	defer rows.Close()
	accounts := make([]domain.ManagedAccount, 0)
	for rows.Next() {
		account, err := r.scanManagedAccount(rows, accountType)
		if err != nil {
			return nil, 0, fmt.Errorf("scan managed account: %w", err)
		}
		accounts = append(accounts, account)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("read managed accounts: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, 0, fmt.Errorf("finish managed account list: %w", err)
	}
	return accounts, total, nil
}

func (r *RegistrationRepository) GetManagedAccount(ctx context.Context, accountType domain.AccountType, id string) (domain.ManagedAccount, error) {
	source, err := managedAccountSource(accountType)
	if err != nil {
		return domain.ManagedAccount{}, err
	}
	row := r.pool.QueryRow(ctx, `SELECT `+managedAccountColumns+` FROM `+source+` WHERE id = $1::uuid`, id)
	account, err := r.scanManagedAccount(row, accountType)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ManagedAccount{}, domain.ErrManagedAccountNotFound
	}
	if err != nil {
		return domain.ManagedAccount{}, fmt.Errorf("get managed account: %w", err)
	}
	return account, nil
}

func (r *RegistrationRepository) scanManagedAccount(row pgx.Row, accountType domain.AccountType) (domain.ManagedAccount, error) {
	account := domain.ManagedAccount{
		AccountType:         accountType,
		CompanyBanAvailable: accountType == domain.AccountTypeCompany && r.companyBanPostingEffects != nil,
	}
	err := row.Scan(&account.ID, &account.Name, &account.Email, &account.AccountStatus, &account.CompanyID,
		&account.Approved, &account.Banned, &account.BanReason, &account.DeactivatedAt, &account.DeletedAt)
	return account, err
}
