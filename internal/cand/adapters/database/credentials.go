package database

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/CSCE-3701-Amara/amara/internal/cand/domain"
)

type CredentialRepository struct {
	pool *pgxpool.Pool
}

func NewCredentialRepository(pool *pgxpool.Pool) *CredentialRepository {
	return &CredentialRepository{pool: pool}
}

func (r *CredentialRepository) List(ctx context.Context, candidateID string) ([]domain.Credential, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT award.id::text, award.amara_title,
		       COALESCE(award.definition_snapshot->>'crest', ''),
		       COALESCE(NULLIF(BTRIM(award.definition_snapshot->>'domain'), ''), award.amara_title),
		       COALESCE(NULLIF(BTRIM(company.display_name), ''), company.legal_name, ''),
		       COALESCE(award.level, ''), award.definition_version, award.awarded_at
		FROM candidate_amarat award
		LEFT JOIN companies company ON company.id = award.company_id
		WHERE award.cand_id = $1::uuid
		ORDER BY award.awarded_at DESC, award.id`, candidateID)
	if err != nil {
		return nil, fmt.Errorf("query candidate credentials: %w", err)
	}
	defer rows.Close()

	credentials := []domain.Credential{}
	for rows.Next() {
		var credential domain.Credential
		if err := rows.Scan(&credential.ID, &credential.Name, &credential.Crest, &credential.Skill,
			&credential.Issuer, &credential.Level, &credential.DefinitionVersion, &credential.AwardedAt); err != nil {
			return nil, fmt.Errorf("scan candidate credential: %w", err)
		}
		credentials = append(credentials, credential)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read candidate credentials: %w", err)
	}
	return credentials, nil
}
