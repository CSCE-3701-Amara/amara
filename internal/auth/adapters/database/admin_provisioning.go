package database

import (
	"context"
	"fmt"
)

func (r *RegistrationRepository) ProvisionSystemAdmin(ctx context.Context, email string, passwordHash, salt []byte) (string, error) {
	tx, _, err := r.beginRegistration(ctx, email)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var id string
	if err := tx.QueryRow(ctx, `INSERT INTO auth_system_administrators (email, password_hash, salt)
		VALUES ($1, $2, $3) RETURNING id::text`, email, passwordHash, salt).Scan(&id); err != nil {
		return "", fmt.Errorf("insert administrator: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit administrator provisioning: %w", err)
	}
	return id, nil
}
