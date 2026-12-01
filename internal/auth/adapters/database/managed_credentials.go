package database

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/auth/adapters/database/sqlc"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (r *RegistrationRepository) CreateManagedAccount(ctx context.Context, adminID, token string, input domain.ManagedAccountCreate, challenge ports.ManagedCredentialChallenge) (domain.ManagedAccount, error) {
	var account domain.ManagedAccount
	tx, queries, err := r.beginRegistration(ctx, input.Email)
	if err != nil {
		return account, err
	}
	defer tx.Rollback(ctx)
	if err := lockAdministrator(ctx, queries, adminID, token); err != nil {
		return account, err
	}

	// Pending accounts cannot log in and have no usable password before activation.
	unusableHash := make([]byte, 32)
	salt := make([]byte, 16)
	if _, err := rand.Read(unusableHash); err != nil {
		return account, err
	}
	if _, err := rand.Read(salt); err != nil {
		return account, err
	}
	var accountID string
	switch input.AccountType {
	case domain.AccountTypeCandidate:
		row, err := queries.CreateCandidateAccount(ctx, sqlc.CreateCandidateAccountParams{
			Name: input.Name, Email: input.Email, PasswordHash: unusableHash, Salt: salt,
			CreatedAt: pgtype.Timestamp{Time: time.Now().UTC(), Valid: true},
		})
		if err != nil {
			return account, err
		}
		accountID = row.ID
	case domain.AccountTypeInterviewer:
		companyID, err := parseUUID(input.CompanyID)
		if err != nil {
			return account, domain.ErrCompanyNotFound
		}
		var approved bool
		err = tx.QueryRow(ctx, `SELECT TRUE FROM companies WHERE id = $1 AND approved
			AND deleted_at IS NULL AND deactivated_at IS NULL AND NOT COALESCE(banned, FALSE) FOR SHARE`, companyID).Scan(&approved)
		if errors.Is(err, pgx.ErrNoRows) {
			return account, domain.ErrCompanyNotFound
		}
		if err != nil {
			return account, err
		}
		row, err := queries.CreateInterviewerAccount(ctx, sqlc.CreateInterviewerAccountParams{
			Column1: companyID, Name: input.Name, Email: input.Email, PasswordHash: unusableHash, Salt: salt,
			CreatedAt: pgtype.Timestamp{Time: time.Now().UTC(), Valid: true},
		})
		if err != nil {
			return account, err
		}
		accountID = row.ID
	case domain.AccountTypeCompany:
		err := tx.QueryRow(ctx, `INSERT INTO companies (id, legal_name, email, password_hash, salt, approved, created_at)
			VALUES (gen_random_uuid(), $1, $2, $3, $4, FALSE, now()) RETURNING id::text`, input.Name, input.Email, unusableHash, salt).Scan(&accountID)
		if err != nil {
			return account, err
		}
	default:
		return account, domain.ErrInvalidRegistration
	}
	account, err = r.issueManagedCredentialChallenge(ctx, tx, adminID, accountID, input.AccountType, "create", "Administrator-created account", true, challenge)
	if err != nil {
		return account, err
	}
	return account, tx.Commit(ctx)
}

func (r *RegistrationRepository) IssueManagedCredentialReset(ctx context.Context, adminID, token string, accountType domain.AccountType, accountID, reason string, challenge ports.ManagedCredentialChallenge) (domain.ManagedAccount, error) {
	var account domain.ManagedAccount
	table, _ := accountActionTable(accountType)
	if table == "" {
		return account, domain.ErrManagedAccountNotFound
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return account, err
	}
	defer tx.Rollback(ctx)
	if err := lockAdministrator(ctx, r.queries.WithTx(tx), adminID, token); err != nil {
		return account, err
	}

	var found bool
	err = tx.QueryRow(ctx, "SELECT TRUE FROM "+table+" WHERE id = $1::uuid AND deleted_at IS NULL FOR UPDATE", accountID).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return account, domain.ErrManagedAccountNotFound
	}
	if err != nil {
		return account, err
	}

	// Reissuing an expired admin activation code keeps the account pending until redeemed.
	var activation bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM auth_managed_credential_challenges WHERE account_type = $1 AND account_id = $2::uuid AND purpose = 'activate'
	)`, string(accountType), accountID).Scan(&activation); err != nil {
		return account, err
	}
	account, err = r.issueManagedCredentialChallenge(ctx, tx, adminID, accountID, accountType, "reset_credentials", reason, activation, challenge)
	if err != nil {
		return account, err
	}
	return account, tx.Commit(ctx)
}

func (r *RegistrationRepository) RequestPasswordReset(ctx context.Context, email string, challenge ports.ManagedCredentialChallenge) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var accountType domain.AccountType
	var accountID, accountEmail string
	err = tx.QueryRow(ctx, `SELECT account_type, account_id::text, email FROM (
		SELECT 'candidate'::text AS account_type, c.id AS account_id, c.email
		FROM candidates c
		WHERE lower(c.email) = lower($1) AND c.account_status = 'active'
			AND c.deleted_at IS NULL AND c.deactivated_at IS NULL AND NOT COALESCE(c.banned, FALSE)
		UNION ALL
		SELECT 'interviewer'::text, i.id, i.email
		FROM interviewers i
		JOIN companies co ON co.id = i.company_id
		WHERE lower(i.email) = lower($1) AND i.account_status = 'active' AND i.banned = FALSE
			AND i.deleted_at IS NULL AND i.deactivated_at IS NULL
			AND co.approved AND co.deleted_at IS NULL AND co.deactivated_at IS NULL AND NOT COALESCE(co.banned, FALSE)
		UNION ALL
		SELECT 'company'::text, co.id, co.email
		FROM companies co
		WHERE lower(co.email) = lower($1) AND co.approved
			AND co.deleted_at IS NULL AND co.deactivated_at IS NULL AND NOT COALESCE(co.banned, FALSE)
		UNION ALL
		SELECT 'system_admin'::text, a.id, a.email
		FROM auth_system_administrators a
		WHERE lower(a.email) = lower($1) AND a.disabled_at IS NULL
	) accounts LIMIT 1`, email).Scan(&accountType, &accountID, &accountEmail)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find password reset account: %w", err)
	}

	var lockQuery string
	switch accountType {
	case domain.AccountTypeCandidate:
		lockQuery = `SELECT TRUE FROM candidates WHERE id = $1::uuid AND account_status = 'active'
			AND deleted_at IS NULL AND deactivated_at IS NULL AND NOT COALESCE(banned, FALSE) FOR UPDATE`
	case domain.AccountTypeInterviewer:
		lockQuery = `SELECT TRUE FROM interviewers WHERE id = $1::uuid AND account_status = 'active'
			AND banned = FALSE AND deleted_at IS NULL AND deactivated_at IS NULL FOR UPDATE`
	case domain.AccountTypeCompany:
		lockQuery = `SELECT TRUE FROM companies WHERE id = $1::uuid AND approved
			AND deleted_at IS NULL AND deactivated_at IS NULL AND NOT COALESCE(banned, FALSE) FOR UPDATE`
	case domain.AccountTypeSystemAdmin:
		lockQuery = `SELECT TRUE FROM auth_system_administrators WHERE id = $1::uuid AND disabled_at IS NULL FOR UPDATE`
	default:
		return nil
	}
	var locked bool
	err = tx.QueryRow(ctx, lockQuery, accountID).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("lock password reset account: %w", err)
	}

	var allowed bool
	err = tx.QueryRow(ctx, `INSERT INTO auth_password_reset_requests (account_type, account_id, requested_at)
		VALUES ($1, $2::uuid, clock_timestamp())
		ON CONFLICT (account_type, account_id) DO UPDATE
		SET requested_at = clock_timestamp()
		WHERE auth_password_reset_requests.requested_at <= clock_timestamp() - interval '1 minute'
		RETURNING TRUE`, string(accountType), accountID).Scan(&allowed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("throttle password reset request: %w", err)
	}

	if _, err := tx.Exec(ctx, `INSERT INTO auth_managed_credential_challenges (account_type, account_id, purpose, code_digest, expires_at)
		VALUES ($1, $2::uuid, 'reset', $3, $4)
		ON CONFLICT (account_type, account_id) DO UPDATE
		SET purpose = 'reset', code_digest = EXCLUDED.code_digest, expires_at = EXCLUDED.expires_at`,
		string(accountType), accountID, challenge.Digest[:], challenge.ExpiresAt); err != nil {
		return fmt.Errorf("store password reset challenge: %w", err)
	}
	deliveryErr := challenge.Deliver(accountEmail, false)
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit password reset challenge: %w", err)
	}
	return deliveryErr
}

func (r *RegistrationRepository) GetAccountPassword(ctx context.Context, accountType domain.AccountType, accountID string) (ports.AccountPassword, error) {
	table := accountPasswordTable(accountType)
	if table == "" {
		return ports.AccountPassword{}, domain.ErrInvalidSession
	}
	var password ports.AccountPassword
	err := r.pool.QueryRow(ctx, "SELECT password_hash, salt FROM "+table+" WHERE id = $1::uuid", accountID).Scan(&password.Hash, &password.Salt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.AccountPassword{}, domain.ErrInvalidSession
	}
	return password, err
}

func (r *RegistrationRepository) ChangeAccountPassword(ctx context.Context, accountType domain.AccountType, accountID string, current ports.AccountPassword, passwordHash, salt []byte) error {
	table := accountPasswordTable(accountType)
	if table == "" {
		return domain.ErrInvalidSession
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, "UPDATE "+table+" SET password_hash = $4, salt = $5 WHERE id = $1::uuid AND password_hash = $2 AND salt = $3",
		accountID, current.Hash, current.Salt, passwordHash, salt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrCurrentPassword
	}
	if _, err := tx.Exec(ctx, "DELETE FROM auth_sessions WHERE account_id = $1::uuid AND account_type = $2", accountID, string(accountType)); err != nil {
		return fmt.Errorf("revoke sessions after authenticated password change: %w", err)
	}
	return tx.Commit(ctx)
}

func accountPasswordTable(accountType domain.AccountType) string {
	switch accountType {
	case domain.AccountTypeCandidate:
		return "candidates"
	case domain.AccountTypeInterviewer:
		return "interviewers"
	case domain.AccountTypeCompany:
		return "companies"
	case domain.AccountTypeSystemAdmin:
		return "auth_system_administrators"
	default:
		return ""
	}
}

func (r *RegistrationRepository) issueManagedCredentialChallenge(ctx context.Context, tx pgx.Tx, adminID, accountID string, accountType domain.AccountType, action, reason string, activation bool, challenge ports.ManagedCredentialChallenge) (domain.ManagedAccount, error) {
	source, err := managedAccountSource(accountType)
	if err != nil {
		return domain.ManagedAccount{}, err
	}
	purpose := "reset"
	if activation {
		purpose = "activate"
	}
	if _, err := tx.Exec(ctx, `INSERT INTO auth_managed_credential_challenges (account_type, account_id, purpose, code_digest, expires_at)
		VALUES ($1, $2::uuid, $3, $4, $5)
		ON CONFLICT (account_type, account_id) DO UPDATE
		SET purpose = EXCLUDED.purpose, code_digest = EXCLUDED.code_digest, expires_at = EXCLUDED.expires_at`,
		string(accountType), accountID, purpose, challenge.Digest[:], challenge.ExpiresAt); err != nil {
		return domain.ManagedAccount{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO auth_account_administration_events (administrator_id, account_id, account_type, action, reason)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5)`, adminID, accountID, string(accountType), action, reason); err != nil {
		return domain.ManagedAccount{}, err
	}
	account, err := r.scanManagedAccount(tx.QueryRow(ctx, "SELECT "+managedAccountColumns+" FROM "+source+" WHERE id = $1::uuid", accountID), accountType)
	if err != nil {
		return account, err
	}
	if err := challenge.Deliver(account.Email, activation); err != nil {
		return account, err
	}
	return account, nil
}

func (r *RegistrationRepository) HasManagedCredentialChallenge(ctx context.Context, digest [32]byte) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM auth_managed_credential_challenges
		WHERE code_digest = $1 AND expires_at > clock_timestamp())`, digest[:]).Scan(&exists)
	return exists, err
}

func (r *RegistrationRepository) CompleteManagedCredentialChallenge(ctx context.Context, digest [32]byte, passwordHash, salt []byte) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var accountType domain.AccountType
	var accountID string
	err = tx.QueryRow(ctx, `SELECT account_type, account_id::text FROM auth_managed_credential_challenges
		WHERE code_digest = $1 AND expires_at > clock_timestamp()`, digest[:]).Scan(&accountType, &accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrInvalidCredentialCode
	}
	if err != nil {
		return err
	}
	sessionType := string(accountType)
	if accountType == domain.AccountTypeSystemAdmin {
		var found bool
		err = tx.QueryRow(ctx, `SELECT TRUE FROM auth_system_administrators
			WHERE id = $1::uuid AND disabled_at IS NULL FOR UPDATE`, accountID).Scan(&found)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrInvalidCredentialCode
		}
		if err != nil {
			return err
		}
	} else {
		table, accountSessionType := accountActionTable(accountType)
		if table == "" {
			return domain.ErrInvalidCredentialCode
		}
		sessionType = accountSessionType
		var found bool
		err = tx.QueryRow(ctx, "SELECT TRUE FROM "+table+" WHERE id = $1::uuid AND deleted_at IS NULL FOR UPDATE", accountID).Scan(&found)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrInvalidCredentialCode
		}
		if err != nil {
			return err
		}
	}
	var purpose string
	err = tx.QueryRow(ctx, `DELETE FROM auth_managed_credential_challenges WHERE account_type = $1 AND account_id = $2::uuid
		AND code_digest = $3 AND expires_at > clock_timestamp() RETURNING purpose`, sessionType, accountID, digest[:]).Scan(&purpose)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrInvalidCredentialCode
	}
	if err != nil {
		return err
	}
	update := ""
	if purpose == "activate" {
		update = ", account_status = 'active'"
		if accountType == domain.AccountTypeCompany {
			update = ", approved = TRUE"
		}
	}
	if accountType == domain.AccountTypeSystemAdmin {
		if _, err := tx.Exec(ctx, `UPDATE auth_system_administrators SET password_hash = $2, salt = $3 WHERE id = $1::uuid`, accountID, passwordHash, salt); err != nil {
			return fmt.Errorf("set administrator password: %w", err)
		}
	} else {
		table, _ := accountActionTable(accountType)
		if _, err := tx.Exec(ctx, "UPDATE "+table+" SET password_hash = $2, salt = $3, updated_at = now()"+update+" WHERE id = $1::uuid", accountID, passwordHash, salt); err != nil {
			return fmt.Errorf("set managed account password: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, "DELETE FROM auth_sessions WHERE account_id = $1::uuid AND account_type = $2", accountID, sessionType); err != nil {
		return fmt.Errorf("revoke sessions after password change: %w", err)
	}
	return tx.Commit(ctx)
}
