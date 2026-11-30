package database

import (
	"context"
	"errors"
	"fmt"

	"github.com/CSCE-3701-Amara/amara/internal/auth/adapters/database/sqlc"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/jackc/pgx/v5"
)

// ConfigureCompanyBanPostingEffects installs the JOB transaction callback at startup.
func (r *RegistrationRepository) ConfigureCompanyBanPostingEffects(apply func(context.Context, pgx.Tx, string, bool) error) {
	r.companyBanPostingEffects = apply
}

func (r *RegistrationRepository) AdministerAccount(ctx context.Context, administratorID, sessionToken string, accountType domain.AccountType, accountID string, action domain.ManagedAccountAction, reason string) (domain.ManagedAccount, error) {
	var account domain.ManagedAccount
	table, sessionType := accountActionTable(accountType)
	if table == "" {
		return account, domain.ErrManagedAccountNotFound
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return account, fmt.Errorf("begin managed account action: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockAdministrator(ctx, r.queries.WithTx(tx), administratorID, sessionToken); err != nil {
		return account, err
	}

	var found bool
	if err := tx.QueryRow(ctx, "SELECT true FROM "+table+" WHERE id = $1::uuid FOR UPDATE", accountID).Scan(&found); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return account, domain.ErrManagedAccountNotFound
		}
		return account, fmt.Errorf("lock managed account: %w", err)
	}

	companyBanAction := accountType == domain.AccountTypeCompany && (action == domain.ManagedAccountBan || action == domain.ManagedAccountUnban)
	if companyBanAction && r.companyBanPostingEffects == nil {
		return account, domain.ErrCompanyBanUnavailable
	}

	var update string
	var condition string
	args := []any{accountID}
	switch action {
	case domain.ManagedAccountBan:
		update, condition = "banned = TRUE, ban_reason = $2", " AND NOT COALESCE(banned, FALSE)"
		args = append(args, reason)
	case domain.ManagedAccountUnban:
		update, condition = "banned = FALSE, ban_reason = NULL", " AND COALESCE(banned, FALSE)"
	case domain.ManagedAccountDeactivate:
		update, condition = "deactivated_at = now()", " AND deactivated_at IS NULL"
	case domain.ManagedAccountReactivate:
		update, condition = "deactivated_at = NULL", " AND deactivated_at IS NOT NULL"
	case domain.ManagedAccountDelete:
		update = "deleted_at = now()"
	default:
		return account, domain.ErrManagedAccountTransition
	}
	result, err := tx.Exec(ctx, "UPDATE "+table+" SET "+update+", updated_at = now() WHERE id = $1::uuid AND deleted_at IS NULL"+condition, args...)
	if err != nil {
		return account, fmt.Errorf("update managed account: %w", err)
	}
	if result.RowsAffected() == 0 {
		return account, domain.ErrManagedAccountTransition
	}
	if action == domain.ManagedAccountBan || action == domain.ManagedAccountDeactivate || action == domain.ManagedAccountDelete {
		if _, err := tx.Exec(ctx, `DELETE FROM auth_sessions WHERE account_id = $1::uuid AND account_type = $2
			OR ($2 = 'company' AND account_type = 'interviewer' AND account_id IN (SELECT id FROM interviewers WHERE company_id = $1::uuid))`, accountID, sessionType); err != nil {
			return account, fmt.Errorf("revoke managed account sessions: %w", err)
		}
	}
	if companyBanAction {
		if err := r.companyBanPostingEffects(ctx, tx, accountID, action == domain.ManagedAccountBan); err != nil {
			return account, fmt.Errorf("apply company ban posting effects: %w", err)
		}
	}

	if _, err := tx.Exec(ctx, `INSERT INTO auth_account_administration_events
		(administrator_id, account_id, account_type, action, reason)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5)`, administratorID, accountID, sessionType, string(action), reason); err != nil {
		return account, fmt.Errorf("record managed account action: %w", err)
	}

	source, err := managedAccountSource(accountType)
	if err != nil {
		return account, err
	}
	account, err = r.scanManagedAccount(tx.QueryRow(ctx, "SELECT "+managedAccountColumns+" FROM "+source+" WHERE id = $1::uuid", accountID), accountType)
	if err != nil {
		return account, fmt.Errorf("read updated managed account: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return account, fmt.Errorf("commit managed account action: %w", err)
	}
	return account, nil
}

func lockAdministrator(ctx context.Context, queries *sqlc.Queries, administratorID, sessionToken string) error {
	adminID, err := parseUUID(administratorID)
	if err != nil {
		return domain.ErrInvalidSession
	}
	if _, err := queries.LockSystemAdminForSession(ctx, adminID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrInvalidSession
		}
		return fmt.Errorf("lock administrator for account action: %w", err)
	}
	if _, err := queries.LockActiveSessionForAccount(ctx, sqlc.LockActiveSessionForAccountParams{
		Token: sessionDigest(sessionToken), Column2: adminID, AccountType: string(domain.AccountTypeSystemAdmin),
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrInvalidSession
		}
		return fmt.Errorf("lock administrator session for account action: %w", err)
	}
	return nil
}
