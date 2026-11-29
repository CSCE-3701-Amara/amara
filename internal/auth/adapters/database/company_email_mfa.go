package database

import (
	"context"
	"errors"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/jackc/pgx/v5"
)

func emailLoginStorage(accountType domain.AccountType) (table, column string, err error) {
	switch accountType {
	case domain.AccountTypeCompany:
		return "auth_company_email_mfa", "company_id", nil
	case domain.AccountTypeInterviewer:
		return "auth_interviewer_mfa_email_challenges", "interviewer_id", nil
	case domain.AccountTypeSystemAdmin:
		return "auth_system_admin_email_mfa", "admin_id", nil
	default:
		return "", "", domain.ErrMFARequired
	}
}

func (r *RegistrationRepository) ReserveEmailLoginCode(ctx context.Context, accountType domain.AccountType, id string, mac []byte, expiresAt, resendAt time.Time) (bool, error) {
	table, column, err := emailLoginStorage(accountType)
	if err != nil {
		return false, err
	}
	accountID, err := parseUUID(id)
	if err != nil {
		return false, err
	}
	result, err := r.pool.Exec(ctx, `INSERT INTO `+table+`
 (`+column+`, code_mac, expires_at, resend_at, attempts_left) VALUES ($1::uuid, $2, $3, $4, 5)
 ON CONFLICT (`+column+`) DO UPDATE SET code_mac = EXCLUDED.code_mac,
 expires_at = EXCLUDED.expires_at, resend_at = EXCLUDED.resend_at, attempts_left = 5
 WHERE `+table+`.resend_at <= now()`, accountID, mac, expiresAt, resendAt)
	return result.RowsAffected() == 1, err
}

func (r *RegistrationRepository) ConsumeEmailLoginCode(ctx context.Context, accountType domain.AccountType, id string, mac []byte) (bool, error) {
	table, column, err := emailLoginStorage(accountType)
	if err != nil {
		return false, err
	}
	accountID, err := parseUUID(id)
	if err != nil {
		return false, err
	}
	var matched bool
	err = r.pool.QueryRow(ctx, `UPDATE `+table+`
 SET attempts_left = CASE WHEN code_mac = $2 THEN 0 ELSE attempts_left - 1 END
 WHERE `+column+` = $1::uuid AND expires_at > now() AND attempts_left > 0
 RETURNING code_mac = $2`, accountID, mac).Scan(&matched)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return matched, err
}

func (r *RegistrationRepository) ReleaseEmailLoginCode(ctx context.Context, accountType domain.AccountType, id string, mac []byte) error {
	table, column, err := emailLoginStorage(accountType)
	if err != nil {
		return err
	}
	accountID, err := parseUUID(id)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `DELETE FROM `+table+` WHERE `+column+` = $1::uuid AND code_mac = $2`, accountID, mac)
	return err
}
