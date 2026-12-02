package database

import (
	"context"

	"github.com/CSCE-3701-Amara/amara/internal/auth/adapters/database/sqlc"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
)

func (r *RegistrationRepository) SetCompanyInterviewerCode(ctx context.Context, companyID string, digest []byte) error {
	id, err := parseUUID(companyID)
	if err != nil {
		return domain.ErrCompanyNotFound
	}
	changed, err := r.queries.SetCompanyInterviewerCode(ctx, sqlc.SetCompanyInterviewerCodeParams{Column1: id, RegistrationSecretHash: digest})
	if err != nil {
		return err
	}
	if changed != 1 {
		return domain.ErrCompanyNotFound
	}
	return nil
}
