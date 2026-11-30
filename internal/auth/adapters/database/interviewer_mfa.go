package database

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/jackc/pgx/v5"
)

func (r *RegistrationRepository) SaveInterviewerMFAEnrollment(ctx context.Context, record ports.MFARecord, proof ports.InterviewerMFAEnrollmentProof, expiresAt time.Time) error {
	id, err := parseUUID(record.AccountID)
	if err != nil {
		return domain.ErrInvalidMFAEnrollmentProof
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	passwordHash, err := r.queries.WithTx(tx).LockInterviewerForSession(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrAccountInactive
	}
	if err != nil {
		return err
	}
	digest := sha256.Sum256(passwordHash)
	if subtle.ConstantTimeCompare(digest[:], proof.PasswordDigest[:]) != 1 {
		return domain.ErrInvalidCredentials
	}
	result, err := tx.Exec(ctx, `INSERT INTO auth_mfa_credentials (account_id, account_type, secret, enabled, created_at)
		VALUES ($1, 'interviewer', $2, FALSE, $3)
		ON CONFLICT (account_id, account_type) DO UPDATE SET
			secret = EXCLUDED.secret, created_at = EXCLUDED.created_at, enabled_at = NULL
		WHERE NOT auth_mfa_credentials.enabled`, id, record.Secret, record.CreatedAt)
	if err != nil {
		return fmt.Errorf("save interviewer authenticator: %w", err)
	}
	if result.RowsAffected() != 1 {
		return domain.ErrMFAAlreadyEnabled
	}
	if _, err := tx.Exec(ctx, `INSERT INTO auth_interviewer_mfa_enrollments
		(interviewer_id, token_digest, password_digest, expires_at) VALUES ($1, $2, $3, $4)
		ON CONFLICT (interviewer_id) DO UPDATE SET token_digest = EXCLUDED.token_digest,
		password_digest = EXCLUDED.password_digest, expires_at = EXCLUDED.expires_at, attempts_left = 5`,
		id, proof.TokenDigest[:], proof.PasswordDigest[:], expiresAt); err != nil {
		return fmt.Errorf("save interviewer enrollment proof: %w", err)
	}
	return tx.Commit(ctx)
}

func (r *RegistrationRepository) ClaimInterviewerMFAEnrollmentAttempt(ctx context.Context, digest [32]byte) (string, []byte, error) {
	var id string
	var secret []byte
	err := r.pool.QueryRow(ctx, `UPDATE auth_interviewer_mfa_enrollments e SET attempts_left = attempts_left - 1
		FROM auth_mfa_credentials m WHERE m.account_id = e.interviewer_id AND m.account_type = 'interviewer'
		AND NOT m.enabled AND e.token_digest = $1 AND e.attempts_left > 0 AND e.expires_at > clock_timestamp()
		RETURNING e.interviewer_id::text, m.secret`, digest[:]).Scan(&id, &secret)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, domain.ErrInvalidMFAEnrollmentProof
	}
	return id, secret, err
}

func (r *RegistrationRepository) ConfirmInterviewerMFAEnrollment(ctx context.Context, accountID string, tokenDigest [32]byte) error {
	id, err := parseUUID(accountID)
	if err != nil {
		return domain.ErrInvalidMFAEnrollmentProof
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	passwordHash, err := r.queries.WithTx(tx).LockInterviewerForSession(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrInvalidMFAEnrollmentProof
	}
	if err != nil {
		return err
	}
	digest := sha256.Sum256(passwordHash)
	result, err := tx.Exec(ctx, `DELETE FROM auth_interviewer_mfa_enrollments WHERE interviewer_id = $1
		AND token_digest = $2 AND password_digest = $3 AND expires_at > clock_timestamp()`, id, tokenDigest[:], digest[:])
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return domain.ErrInvalidMFAEnrollmentProof
	}
	result, err = tx.Exec(ctx, `UPDATE auth_mfa_credentials SET enabled = TRUE, enabled_at = now()
		WHERE account_id = $1 AND account_type = 'interviewer' AND NOT enabled`, id)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return domain.ErrInvalidMFAEnrollmentProof
	}
	return tx.Commit(ctx)
}
