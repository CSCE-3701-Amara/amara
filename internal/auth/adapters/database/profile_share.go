package database

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
)

func (r *ProfileRepository) CreateCandidateProfileShare(ctx context.Context, id string) (string, error) {
	accountID, err := parseUUID(id)
	if err != nil {
		return "", domain.ErrProfileNotFound
	}
	token, err := r.queries.CreateCandidateProfileShare(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", domain.ErrAccountInactive
	}
	if err != nil {
		return "", fmt.Errorf("create candidate profile share: %w", err)
	}
	return token, nil
}

func (r *ProfileRepository) GetSharedCandidateProfile(ctx context.Context, token string) (domain.SharedCandidateProfile, error) {
	shareToken, err := parseUUID(token)
	if err != nil {
		return domain.SharedCandidateProfile{}, domain.ErrProfileNotFound
	}
	row, err := r.queries.GetSharedCandidateProfile(ctx, shareToken)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.SharedCandidateProfile{}, domain.ErrProfileNotFound
	}
	if err != nil {
		return domain.SharedCandidateProfile{}, fmt.Errorf("get shared candidate profile: %w", err)
	}
	return domain.SharedCandidateProfile{
		Name:              row.Name,
		Biography:         row.Biography.String,
		YearsOfExperience: intPtr(row.YearsOfExperience),
		GithubProfile:     row.GithubProfile.String,
		LinkedinProfile:   row.LinkedinProfile.String,
		PortfolioLink:     row.PortfolioLink.String,
	}, nil
}
