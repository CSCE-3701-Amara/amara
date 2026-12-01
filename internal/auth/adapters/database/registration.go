package database

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/CSCE-3701-Amara/amara/internal/auth/adapters/database/sqlc"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
)

type RegistrationRepository struct {
	queries                  *sqlc.Queries
	pool                     *pgxpool.Pool
	companyBanPostingEffects func(context.Context, pgx.Tx, string, bool) error
}

func (r *RegistrationRepository) FindCredentials(ctx context.Context, email string) (ports.Credentials, error) {
	row, err := r.queries.FindCredentials(ctx, strings.ToLower(strings.TrimSpace(email)))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.Credentials{}, domain.ErrInvalidCredentials
		}
		return ports.Credentials{}, fmt.Errorf("query login credentials: %w", err)
	}
	if !row.Deactivated.Valid {
		return ports.Credentials{}, fmt.Errorf("query login credentials: invalid deactivated value")
	}
	deactivated := row.Deactivated.Bool
	companyID, ok := row.CompanyID.(string)
	if !ok {
		return ports.Credentials{}, fmt.Errorf("query login credentials: invalid company id")
	}
	return ports.Credentials{
		ID: row.ID, Email: row.Email, AccountType: domain.AccountType(row.AccountType),
		PasswordHash: row.PasswordHash, Salt: row.Salt, Status: row.AccountStatus,
		Deactivated: deactivated, Banned: row.Banned, CompanyID: companyID,
		CompanyApproved: row.CompanyApproved,
	}, nil
}

func (r *RegistrationRepository) CreateSession(ctx context.Context, session ports.Session) error {
	if r == nil || r.pool == nil {
		return errors.New("session creation database is not configured")
	}
	accountID, err := parseUUID(session.AccountID)
	if err != nil {
		return fmt.Errorf("parse session account id: %w", err)
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin session creation: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	queries := r.queries.WithTx(tx)
	var currentHash []byte
	var lockErr error
	switch session.AccountType {
	case domain.AccountTypeCandidate:
		currentHash, lockErr = queries.LockCandidateForSession(ctx, accountID)
	case domain.AccountTypeInterviewer:
		currentHash, lockErr = queries.LockInterviewerForSession(ctx, accountID)
	case domain.AccountTypeCompany:
		currentHash, lockErr = queries.LockCompanyForSession(ctx, accountID)
	case domain.AccountTypeSystemAdmin:
		currentHash, lockErr = queries.LockSystemAdminForSession(ctx, accountID)
	default:
		return domain.ErrInvalidSession
	}
	if lockErr != nil {
		if errors.Is(lockErr, pgx.ErrNoRows) {
			return domain.ErrAccountInactive
		}
		return fmt.Errorf("lock session account: %w", lockErr)
	}
	if session.AuthenticatedPasswordHash != nil && subtle.ConstantTimeCompare(currentHash, session.AuthenticatedPasswordHash) != 1 {
		return domain.ErrInvalidCredentials
	}
	if err := queries.CreateSession(ctx, sqlc.CreateSessionParams{
		Token: sessionDigest(session.Token), Column2: accountID, AccountType: string(session.AccountType),
		ExpiresAt: pgtype.Timestamp{Time: session.ExpiresAt, Valid: true},
	}); err != nil {
		return fmt.Errorf("insert session: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit session creation: %w", err)
	}
	return nil
}

func (r *RegistrationRepository) TerminateSession(ctx context.Context, token string) error {
	if strings.TrimSpace(token) == "" {
		return domain.ErrInvalidSession
	}
	if r.queries == nil {
		return errors.New("session termination database is not configured")
	}
	return r.queries.TerminateSession(ctx, sessionDigest(token))
}

func (r *RegistrationRepository) PerformAccountAction(ctx context.Context, accountID, sessionToken string, accountType domain.AccountType, action domain.AccountAction) error {
	if r == nil || r.pool == nil {
		return errors.New("account action database is not configured")
	}
	accountID = strings.TrimSpace(accountID)
	sessionToken = strings.TrimSpace(sessionToken)
	if accountID == "" || sessionToken == "" {
		return domain.ErrInvalidSession
	}
	if err := action.Validate(); err != nil {
		return err
	}
	table, sessionType := accountActionTable(accountType)
	if table == "" {
		return domain.ErrInvalidSession
	}
	accountUUID, err := parseUUID(accountID)
	if err != nil {
		return domain.ErrInvalidSession
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin account action: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	queries := r.queries.WithTx(tx)
	var locked int
	if err := tx.QueryRow(ctx, "SELECT 1 FROM "+table+" WHERE id = $1::uuid FOR UPDATE", accountID).Scan(&locked); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrInvalidSession
		}
		return fmt.Errorf("lock account: %w", err)
	}
	if _, err := queries.LockActiveSessionForAccount(ctx, sqlc.LockActiveSessionForAccountParams{
		Token: sessionDigest(sessionToken), Column2: accountUUID, AccountType: sessionType,
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrInvalidSession
		}
		return fmt.Errorf("lock account session: %w", err)
	}

	column := "deactivated_at"
	if action == domain.AccountActionDelete {
		column = "deleted_at"
	}
	result, err := tx.Exec(ctx, "UPDATE "+table+" SET "+column+" = now(), updated_at = now() WHERE id = $1::uuid AND deleted_at IS NULL AND deactivated_at IS NULL", accountID)
	if err != nil {
		return fmt.Errorf("update %s account: %w", string(accountType), err)
	}
	if result.RowsAffected() == 0 {
		return domain.ErrInvalidSession
	}
	if _, err := tx.Exec(ctx, `DELETE FROM auth_sessions WHERE account_id = $1::uuid AND account_type = $2`, accountID, sessionType); err != nil {
		return fmt.Errorf("terminate account session: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit account action: %w", err)
	}
	return nil
}

func accountActionTable(accountType domain.AccountType) (string, string) {
	switch accountType {
	case domain.AccountTypeCandidate:
		return "candidates", string(domain.AccountTypeCandidate)
	case domain.AccountTypeInterviewer:
		return "interviewers", string(domain.AccountTypeInterviewer)
	case domain.AccountTypeCompany:
		return "companies", string(domain.AccountTypeCompany)
	default:
		return "", ""
	}
}

func NewRegistrationRepository(pool *pgxpool.Pool) (*RegistrationRepository, error) {
	if pool == nil {
		return nil, errors.New("database pool must not be nil")
	}
	return &RegistrationRepository{queries: sqlc.New(pool), pool: pool}, nil
}

func NewRegistrationRepositoryWithQueries(queries *sqlc.Queries) (*RegistrationRepository, error) {
	if queries == nil {
		return nil, errors.New("database queries must not be nil")
	}
	return &RegistrationRepository{queries: queries}, nil
}

func (r *RegistrationRepository) ValidateSession(ctx context.Context, token string) (ports.Identity, error) {
	if r.pool == nil {
		return ports.Identity{}, errors.New("session validation database is not configured")
	}
	row, err := r.queries.ValidateSession(ctx, sessionDigest(token))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.Identity{}, domain.ErrInvalidSession
		}
		return ports.Identity{}, fmt.Errorf("validate session: %w", err)
	}
	return ports.Identity{
		AccountID: row.SAccountID, AccountType: domain.AccountType(row.AccountType),
		CompanyID: row.CompanyID, ExpiresAt: row.ExpiresAt.Time,
	}, nil
}

func (r *RegistrationRepository) EmailExists(ctx context.Context, email string) (bool, error) {
	exists, err := r.queries.EmailExists(ctx, email)
	if err != nil {
		return false, fmt.Errorf("query registration email: %w", err)
	}
	return exists, nil
}

func (r *RegistrationRepository) FindApprovedCompanyBySecret(ctx context.Context, secret string) (string, error) {
	secretHash := sha256.Sum256([]byte(secret))
	companyID, err := r.queries.FindApprovedCompanyBySecret(ctx, secretHash[:])
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", domain.ErrCompanyNotFound
		}
		return "", fmt.Errorf("query company association: %w", err)
	}
	return companyID, nil
}

// beginRegistration serializes the email namespace shared by all account tables.
// The preflight in the application is advisory; the check after this lock is
// authoritative and uses a fresh READ COMMITTED snapshot after any lock wait.
func (r *RegistrationRepository) beginRegistration(ctx context.Context, email string) (pgx.Tx, *sqlc.Queries, error) {
	if r == nil || r.pool == nil {
		return nil, nil, errors.New("registration database is not configured")
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, nil, err
	}
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(lower(btrim($1)), 0))`, email); err != nil {
		_ = tx.Rollback(ctx)
		return nil, nil, err
	}
	queries := r.queries.WithTx(tx)
	exists, err := queries.EmailExists(ctx, strings.ToLower(strings.TrimSpace(email)))
	if err != nil || exists {
		_ = tx.Rollback(ctx)
		if err != nil {
			return nil, nil, err
		}
		return nil, nil, domain.ErrEmailAlreadyExists
	}
	return tx, queries, nil
}

func (r *RegistrationRepository) CreateCandidate(ctx context.Context, name, email string, passwordHash, salt []byte, createdAt time.Time) (domain.Account, error) {
	tx, queries, err := r.beginRegistration(ctx, email)
	if err != nil {
		return domain.Account{}, err
	}
	defer tx.Rollback(ctx)
	row, err := queries.CreateCandidateAccount(ctx, sqlc.CreateCandidateAccountParams{
		Name: name, Email: email, PasswordHash: passwordHash, Salt: salt, CreatedAt: pgtype.Timestamp{Time: createdAt, Valid: true},
	})
	if err != nil {
		return domain.Account{}, mapCreateError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Account{}, fmt.Errorf("commit registration: %w", err)
	}
	return domain.Account{
		ID: row.ID, Type: domain.AccountTypeCandidate, Email: row.Email,
		Status: row.AccountStatus, CreatedAt: row.CreatedAt.Time.UTC().Format(time.RFC3339),
	}, nil
}

func (r *RegistrationRepository) CreateInterviewer(ctx context.Context, name, email string, passwordHash, salt []byte, companyID string, createdAt time.Time) (domain.Account, error) {
	companyUUID, err := parseUUID(companyID)
	if err != nil {
		return domain.Account{}, fmt.Errorf("parse company id: %w", err)
	}
	tx, queries, err := r.beginRegistration(ctx, email)
	if err != nil {
		return domain.Account{}, err
	}
	defer tx.Rollback(ctx)
	row, err := queries.CreateInterviewerAccount(ctx, sqlc.CreateInterviewerAccountParams{
		Column1: companyUUID, Name: name, Email: email, PasswordHash: passwordHash, Salt: salt, CreatedAt: pgtype.Timestamp{Time: createdAt, Valid: true},
	})
	if err != nil {
		return domain.Account{}, mapCreateError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Account{}, fmt.Errorf("commit registration: %w", err)
	}
	return domain.Account{
		ID: row.ID, Type: domain.AccountTypeInterviewer, Email: row.Email,
		Status: row.AccountStatus, CreatedAt: row.CreatedAt.Time.UTC().Format(time.RFC3339),
	}, nil
}

func (r *RegistrationRepository) SaveVerificationChallenge(ctx context.Context, challenge ports.VerificationChallenge) error {
	accountUUID, err := parseUUID(challenge.AccountID)
	if err != nil {
		return fmt.Errorf("parse account id: %w", err)
	}
	if err := r.queries.SaveEmailVerificationChallenge(ctx, sqlc.SaveEmailVerificationChallengeParams{
		Column1: accountUUID, AccountType: string(challenge.AccountType),
		CodeHash: challenge.CodeHash, ExpiresAt: pgtype.Timestamp{Time: challenge.ExpiresAt, Valid: true},
		Recipient: challenge.Recipient,
	}); err != nil {
		return fmt.Errorf("insert verification challenge: %w", err)
	}

	return nil
}

func (r *RegistrationRepository) FindPendingVerification(ctx context.Context, email string) (ports.PendingVerification, error) {
	row, err := r.queries.FindPendingVerification(ctx, email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.PendingVerification{}, domain.ErrPendingVerificationNotFound
		}

		return ports.PendingVerification{}, fmt.Errorf("query pending verification: %w", err)
	}

	accountType := domain.AccountType(row.AccountType)
	return ports.PendingVerification{
		Account: domain.Account{
			ID: row.ID, Type: accountType, Email: row.Email,
			Status: row.AccountStatus, CreatedAt: row.CreatedAt.Time.UTC().Format(time.RFC3339),
		},
		Recipient:    row.Recipient,
		PasswordHash: row.PasswordHash, Salt: row.Salt,
		ExpiresAt: row.ExpiresAt.Time.UTC(),
	}, nil
}

func (r *RegistrationRepository) Activate(ctx context.Context, email string, codeHash []byte, now time.Time) (domain.Account, error) {
	if r == nil || r.pool == nil {
		return domain.Account{}, errors.New("account activation database is not configured")
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Account{}, fmt.Errorf("begin account activation: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var accountID, accountType, accountEmail string
	var expiresAt time.Time
	err = tx.QueryRow(ctx, `
		SELECT c.account_id::text, c.account_type, d.recipient, c.expires_at
		FROM auth_email_verification_challenges c
		JOIN auth_email_verification_deliveries d
		  ON d.account_id = c.account_id AND d.account_type = c.account_type
		WHERE lower(d.recipient) = lower($1)
		  AND c.code_hash = $2
		  AND c.consumed_at IS NULL
		FOR UPDATE`, email, codeHash).Scan(&accountID, &accountType, &accountEmail, &expiresAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Account{}, domain.ErrInvalidVerificationCode
		}
		return domain.Account{}, fmt.Errorf("lookup verification challenge: %w", err)
	}
	if !expiresAt.After(now) {
		return domain.Account{}, domain.ErrInvalidVerificationCode
	}

	var status string
	var createdAt time.Time
	switch domain.AccountType(accountType) {
	case domain.AccountTypeCandidate:
		err = tx.QueryRow(ctx, `UPDATE candidates SET account_status = 'active' WHERE id = $1::uuid AND account_status = 'pending_verification' RETURNING account_status, created_at`, accountID).Scan(&status, &createdAt)
	case domain.AccountTypeInterviewer:
		err = tx.QueryRow(ctx, `UPDATE interviewers SET account_status = 'active' WHERE id = $1::uuid AND account_status = 'pending_verification' RETURNING account_status, created_at`, accountID).Scan(&status, &createdAt)
	default:
		return domain.Account{}, domain.ErrInvalidVerificationCode
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Account{}, domain.ErrInvalidVerificationCode
		}
		return domain.Account{}, fmt.Errorf("activate %s account: %w", accountType, err)
	}
	if _, err := tx.Exec(ctx, `UPDATE auth_email_verification_challenges SET consumed_at = $1 WHERE account_id = $2::uuid AND account_type = $3 AND consumed_at IS NULL`, now, accountID, accountType); err != nil {
		return domain.Account{}, fmt.Errorf("consume verification challenge: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Account{}, fmt.Errorf("commit account activation: %w", err)
	}
	return domain.Account{
		ID: accountID, Type: domain.AccountType(accountType), Email: accountEmail,
		Status: status, CreatedAt: createdAt.UTC().Format(time.RFC3339),
	}, nil
}

func (r *RegistrationRepository) RegistrationNumberExists(ctx context.Context, number string) (bool, error) {
	exists, err := r.queries.CompanyRegistrationNumberExists(ctx, number)
	if err != nil {
		return false, fmt.Errorf("query registration number: %w", err)
	}
	return exists, nil
}

func (r *RegistrationRepository) CreateCompanyRegistration(ctx context.Context, record ports.CompanyRegistrationRecord) (domain.Account, error) {
	tx, queries, err := r.beginRegistration(ctx, record.Email)
	if err != nil {
		return domain.Account{}, err
	}
	defer tx.Rollback(ctx)
	row, err := queries.CreateCompanyRegistration(ctx, sqlc.CreateCompanyRegistrationParams{
		CompanyName: record.CompanyName, RegistrationNumber: record.RegistrationNumber,
		RequesterName: pgtype.Text{String: record.RequesterName, Valid: record.RequesterName != ""},
		Email:         record.Email, PasswordHash: record.PasswordHash, Salt: record.Salt,
		CreatedAt: pgtype.Timestamp{Time: record.CreatedAt, Valid: true},
	})
	if err != nil {
		return domain.Account{}, mapCreateError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Account{}, fmt.Errorf("commit registration: %w", err)
	}
	return domain.Account{
		ID: row.ID, Type: "company", Email: row.Email, Status: row.Status,
		CreatedAt: row.CreatedAt.Time.UTC().Format(time.RFC3339),
	}, nil
}

func (r *RegistrationRepository) GetMFASecret(ctx context.Context, accountID string, accountType domain.AccountType) (ports.MFARecord, error) {
	accountUUID, err := parseUUID(accountID)
	if err != nil {
		return ports.MFARecord{}, err
	}
	row, err := r.queries.GetMFASecret(ctx, sqlc.GetMFASecretParams{
		Column1: accountUUID, AccountType: string(accountType),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ports.MFARecord{}, ports.ErrMFANotConfigured
		}
		return ports.MFARecord{}, fmt.Errorf("query MFA credentials: %w", err)
	}
	return ports.MFARecord{
		AccountID: row.AccountID, AccountType: domain.AccountType(row.AccountType),
		Secret: row.Secret, Enabled: row.Enabled, CreatedAt: row.CreatedAt.Time,
	}, nil
}

// MFAEnrollmentEmail returns the email bound to an active account so the
// authenticated enrollment UI can label its authenticator entry. The caller
// supplies the identity from a validated session, never an arbitrary target.
func (r *RegistrationRepository) MFAEnrollmentEmail(ctx context.Context, accountID string, accountType domain.AccountType) (string, error) {
	id, err := parseUUID(accountID)
	if err != nil {
		return "", domain.ErrAccountInactive
	}
	var email string
	switch accountType {
	case domain.AccountTypeCandidate:
		err = r.pool.QueryRow(ctx, `SELECT email FROM candidates WHERE id=$1 AND account_status='active' AND deleted_at IS NULL AND deactivated_at IS NULL AND NOT COALESCE(banned,FALSE)`, id).Scan(&email)
	case domain.AccountTypeInterviewer:
		err = r.pool.QueryRow(ctx, `SELECT i.email FROM interviewers i JOIN companies c ON c.id=i.company_id WHERE i.id=$1 AND i.account_status='active' AND i.deleted_at IS NULL AND i.deactivated_at IS NULL AND NOT COALESCE(i.banned,FALSE) AND c.approved AND c.deleted_at IS NULL AND c.deactivated_at IS NULL AND NOT COALESCE(c.banned,FALSE)`, id).Scan(&email)
	case domain.AccountTypeCompany:
		err = r.pool.QueryRow(ctx, `SELECT email FROM companies WHERE id=$1 AND approved AND deleted_at IS NULL AND deactivated_at IS NULL AND NOT COALESCE(banned,FALSE)`, id).Scan(&email)
	default:
		return "", domain.ErrAccountForbidden
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", domain.ErrAccountInactive
	}
	if err != nil {
		return "", fmt.Errorf("load MFA enrollment account email: %w", err)
	}
	return email, nil
}

func (r *RegistrationRepository) SaveMFASecret(ctx context.Context, record ports.MFARecord) error {
	accountUUID, err := parseUUID(record.AccountID)
	if err != nil {
		return err
	}
	return r.queries.SaveMFASecret(ctx, sqlc.SaveMFASecretParams{
		Column1: accountUUID, AccountType: string(record.AccountType), Secret: record.Secret,
		CreatedAt: pgtype.Timestamp{Time: record.CreatedAt, Valid: true},
	})
}

func (r *RegistrationRepository) EnableMFA(ctx context.Context, accountID string, accountType domain.AccountType) error {
	accountUUID, err := parseUUID(accountID)
	if err != nil {
		return err
	}
	return r.queries.EnableMFA(ctx, sqlc.EnableMFAParams{
		Column1: accountUUID, AccountType: string(accountType),
		EnabledAt: pgtype.Timestamp{Time: time.Now().UTC(), Valid: true},
	})
}

func parseUUID(value string) (pgtype.UUID, error) {
	compact := strings.ReplaceAll(value, "-", "")
	if len(compact) != 32 {
		return pgtype.UUID{}, fmt.Errorf("invalid UUID %q", value)
	}
	bytes, err := hex.DecodeString(compact)
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("invalid UUID %q: %w", value, err)
	}
	var result pgtype.UUID
	copy(result.Bytes[:], bytes)
	result.Valid = true
	return result, nil
}

func mapCreateError(err error) error {
	var constraintError *pgconn.PgError
	if errors.As(err, &constraintError) && constraintError.Code == "23505" {
		if constraintError.ConstraintName == "auth_company_registration_number_idx" {
			return domain.ErrCompanyRegistrationExists
		}
		return domain.ErrEmailAlreadyExists
	}
	return fmt.Errorf("insert account: %w", err)
}

// sessionDigest is what auth_sessions stores instead of the bearer token. A
// leaked database row (backup, replica, log) cannot be replayed as a cookie,
// while lookups stay a single indexed equality on the digest.
func sessionDigest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
