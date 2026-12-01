package database

import (
	"context"
	"errors"
	"fmt"

	"github.com/CSCE-3701-Amara/amara/internal/auth/adapters/database/sqlc"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/jackc/pgx/v5"
)

func (r *RegistrationRepository) SaveOAuthFlow(ctx context.Context, flow ports.OAuthFlow) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO auth_oauth_flows
		(token_hash, provider, purpose, code_verifier, candidate_id, session_hash, expires_at)
		VALUES ($1, $2, $3, $4, NULLIF($5, '')::uuid, $6, $7)`,
		sessionDigest(flow.Token), flow.Provider, flow.Purpose, flow.CodeVerifier, flow.CandidateID, flow.SessionHash, flow.ExpiresAt)
	return err
}

func (r *RegistrationRepository) ConsumeOAuthFlow(ctx context.Context, token, provider, purpose string) (ports.OAuthFlow, error) {
	var flow ports.OAuthFlow
	err := r.pool.QueryRow(ctx, `DELETE FROM auth_oauth_flows
		WHERE token_hash = $1 AND expires_at > now()
		  AND ($2 = '' OR provider = $2)
		  AND (purpose = $3 OR ($3 = 'callback' AND purpose IN ('login', 'link')))
		RETURNING provider, purpose, code_verifier, COALESCE(candidate_id::text, ''), session_hash, expires_at`,
		sessionDigest(token), provider, purpose).Scan(&flow.Provider, &flow.Purpose, &flow.CodeVerifier, &flow.CandidateID, &flow.SessionHash, &flow.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.OAuthFlow{}, domain.ErrOAuthFlowInvalid
	}
	return flow, err
}

func (r *RegistrationRepository) LinkedOAuthProviders(ctx context.Context, candidateID string) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT provider FROM auth_oauth_identities WHERE candidate_id = $1::uuid ORDER BY provider`, candidateID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (r *RegistrationRepository) LinkOAuthIdentity(ctx context.Context, candidateID, sessionHash, provider, subject string) error {
	id, err := parseUUID(candidateID)
	if err != nil {
		return domain.ErrInvalidSession
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	queries := r.queries.WithTx(tx)
	if _, err := queries.LockCandidateForSession(ctx, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrInvalidSession
		}
		return err
	}
	if _, err := queries.LockActiveSessionForAccount(ctx, sqlc.LockActiveSessionForAccountParams{
		Token: sessionHash, Column2: id, AccountType: string(domain.AccountTypeCandidate),
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrInvalidSession
		}
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO auth_oauth_identities (provider, subject, candidate_id)
		VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, provider, subject, id); err != nil {
		return err
	}
	var linkedID string
	err = tx.QueryRow(ctx, `SELECT candidate_id::text FROM auth_oauth_identities WHERE provider = $1 AND subject = $2`, provider, subject).Scan(&linkedID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && linkedID != candidateID) {
		return domain.ErrOAuthLinkInUse
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *RegistrationRepository) FindOAuthCandidate(ctx context.Context, provider, subject string) (string, error) {
	var candidateID string
	err := r.pool.QueryRow(ctx, `SELECT candidate_id::text FROM auth_oauth_identities
		WHERE provider = $1 AND subject = $2`, provider, subject).Scan(&candidateID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", domain.ErrOAuthUnlinked
	}
	return candidateID, err
}

func (r *RegistrationRepository) PurgeExpiredOAuthFlows(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM auth_oauth_flows WHERE expires_at <= now()`)
	if err != nil {
		return fmt.Errorf("delete expired provider sign-in flows: %w", err)
	}
	return nil
}
