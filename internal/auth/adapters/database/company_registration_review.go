package database

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
)

type companyRegistrationReviewRow struct {
	id                        string
	companyName               string
	registrationNumber        string
	requesterName             pgtype.Text
	email                     string
	status                    string
	createdAt                 pgtype.Timestamp
	reviewedAt                pgtype.Timestamp
	reviewReason              pgtype.Text
	verificationSource        pgtype.Text
	verificationReference     pgtype.Text
	requesterIdentityVerified bool
	requesterIdentityMethod   pgtype.Text
}

type companyReviewScanner interface{ Scan(...any) error }

func scanCompanyRegistrationReview(scanner companyReviewScanner, row *companyRegistrationReviewRow) error {
	return scanner.Scan(&row.id, &row.companyName, &row.registrationNumber, &row.requesterName,
		&row.email, &row.status, &row.createdAt, &row.reviewedAt, &row.reviewReason,
		&row.verificationSource, &row.verificationReference, &row.requesterIdentityVerified,
		&row.requesterIdentityMethod)
}

func readCompanyRegistrationReview(ctx context.Context, queryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, id pgtype.UUID, lock bool) (companyRegistrationReviewRow, error) {
	var row companyRegistrationReviewRow
	query := `SELECT id::text, company_name, registration_number, requester_name, email, status,
		created_at, reviewed_at, review_reason, verification_source, verification_reference,
		requester_identity_verified, requester_identity_method
		FROM auth_company_registration_requests WHERE id=$1`
	if lock {
		query += ` FOR UPDATE`
	}
	err := scanCompanyRegistrationReview(queryer.QueryRow(ctx, query, id), &row)
	return row, err
}

func (row companyRegistrationReviewRow) domain() domain.CompanyRegistrationReview {
	review := domain.CompanyRegistrationReview{
		ID: row.id, CompanyName: row.companyName, RegistrationNumber: row.registrationNumber,
		Email: row.email, Status: row.status, CreatedAt: row.createdAt.Time.UTC(),
		RequesterIdentityVerified: row.requesterIdentityVerified,
	}
	if row.requesterName.Valid {
		review.RequesterName = &row.requesterName.String
	}
	if row.reviewedAt.Valid {
		value := row.reviewedAt.Time.UTC()
		review.ReviewedAt = &value
	}
	if row.reviewReason.Valid {
		review.ReviewReason = &row.reviewReason.String
	}
	if row.verificationSource.Valid {
		review.VerificationSource = &row.verificationSource.String
	}
	if row.verificationReference.Valid {
		review.VerificationReference = &row.verificationReference.String
	}
	if row.requesterIdentityMethod.Valid {
		review.RequesterIdentityMethod = &row.requesterIdentityMethod.String
	}
	return review
}

func (r *RegistrationRepository) ListCompanyRegistrationReviews(ctx context.Context, status string, limit int32, offset int64) (domain.CompanyRegistrationPage, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return domain.CompanyRegistrationPage{}, err
	}
	defer tx.Rollback(ctx)
	total, err := r.queries.WithTx(tx).CountCompanyRegistrationReviews(ctx, status)
	if err != nil {
		return domain.CompanyRegistrationPage{}, err
	}
	rows, err := tx.Query(ctx, `SELECT id::text, company_name, registration_number, requester_name,
		email, status, created_at, reviewed_at, review_reason, verification_source,
		verification_reference, requester_identity_verified, requester_identity_method
		FROM auth_company_registration_requests WHERE status=$1
		ORDER BY created_at ASC, id ASC LIMIT $2 OFFSET $3`, status, limit, offset)
	if err != nil {
		return domain.CompanyRegistrationPage{}, err
	}
	defer rows.Close()
	reviews := make([]domain.CompanyRegistrationReview, 0, limit)
	for rows.Next() {
		var row companyRegistrationReviewRow
		if err := scanCompanyRegistrationReview(rows, &row); err != nil {
			return domain.CompanyRegistrationPage{}, err
		}
		reviews = append(reviews, row.domain())
	}
	if err := rows.Err(); err != nil {
		return domain.CompanyRegistrationPage{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.CompanyRegistrationPage{}, err
	}
	return domain.CompanyRegistrationPage{
		Data: reviews, Pagination: domain.CompanyRegistrationPagination{Limit: limit, Offset: offset, Total: total},
	}, nil
}

func (r *RegistrationRepository) GetCompanyRegistrationReview(ctx context.Context, id string) (domain.CompanyRegistrationReview, error) {
	requestID, err := parseUUID(id)
	if err != nil {
		return domain.CompanyRegistrationReview{}, domain.ErrInvalidCompanyRegistrationRequestID
	}
	row, err := readCompanyRegistrationReview(ctx, r.pool, requestID, false)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CompanyRegistrationReview{}, domain.ErrCompanyRegistrationNotFound
	}
	if err != nil {
		return domain.CompanyRegistrationReview{}, err
	}
	return row.domain(), nil
}

func (r *RegistrationRepository) ReviewCompanyRegistration(ctx context.Context, id, reviewer string, decision domain.CompanyRegistrationDecision) (domain.CompanyRegistrationReview, error) {
	requestID, err := parseUUID(id)
	if err != nil {
		return domain.CompanyRegistrationReview{}, domain.ErrInvalidCompanyRegistrationRequestID
	}
	reviewerID, err := parseUUID(reviewer)
	if err != nil {
		return domain.CompanyRegistrationReview{}, fmt.Errorf("invalid reviewer account: %w", err)
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.CompanyRegistrationReview{}, err
	}
	defer tx.Rollback(ctx)
	queries := r.queries.WithTx(tx)
	row, err := readCompanyRegistrationReview(ctx, tx, requestID, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CompanyRegistrationReview{}, domain.ErrCompanyRegistrationNotFound
	}
	if err != nil {
		return domain.CompanyRegistrationReview{}, err
	}
	var lastReview struct {
		ReviewerID                string
		Decision                  string
		Reason                    string
		VerificationSource        pgtype.Text
		VerificationReference     pgtype.Text
		RequesterIdentityVerified bool
		RequesterIdentityMethod   pgtype.Text
	}
	err = tx.QueryRow(ctx, `SELECT reviewer_id::text, decision, reason, verification_source,
		verification_reference, requester_identity_verified, requester_identity_method
		FROM auth_company_registration_review_events WHERE request_id=$1 ORDER BY id DESC LIMIT 1`, requestID).
		Scan(&lastReview.ReviewerID, &lastReview.Decision, &lastReview.Reason,
			&lastReview.VerificationSource, &lastReview.VerificationReference,
			&lastReview.RequesterIdentityVerified, &lastReview.RequesterIdentityMethod)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return domain.CompanyRegistrationReview{}, err
	}
	if err == nil && lastReview.ReviewerID == uuidString(reviewerID) && lastReview.Decision == decision.Decision && lastReview.Reason == decision.Reason &&
		lastReview.VerificationSource.String == decision.VerificationSource && lastReview.VerificationReference.String == decision.VerificationReference &&
		lastReview.RequesterIdentityVerified == decision.RequesterIdentityVerified && lastReview.RequesterIdentityMethod.String == decision.RequesterIdentityMethod {
		return row.domain(), nil
	}
	if row.status != domain.PendingReview {
		return domain.CompanyRegistrationReview{}, domain.ErrCompanyRegistrationReviewed
	}
	var status string
	switch decision.Decision {
	case domain.ApproveCompanyRegistration:
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(lower(btrim($1)), 0))`, row.email); err != nil {
			return domain.CompanyRegistrationReview{}, err
		}
		provisioned, err := queries.ProvisionApprovedCompany(ctx, requestID)
		if err != nil {
			return domain.CompanyRegistrationReview{}, err
		}
		if provisioned != 1 {
			return domain.CompanyRegistrationReview{}, domain.ErrCompanyRegistrationExists
		}
		status = domain.CompanyRegistrationApproved
	case domain.RejectCompanyRegistration:
		status = domain.CompanyRegistrationRejected
	case domain.RequestCompanyInformation:
		status = domain.PendingReview
	default:
		return domain.CompanyRegistrationReview{}, domain.ErrInvalidCompanyReview
	}
	if _, err := tx.Exec(ctx, `UPDATE auth_company_registration_requests SET status=$2,
		reviewed_at=now() AT TIME ZONE 'UTC', review_reason=$3, verification_source=$4,
		verification_reference=$5, requester_identity_verified=$6, requester_identity_method=$7
		WHERE id=$1`, requestID, status, decision.Reason, nullIfEmpty(decision.VerificationSource),
		nullIfEmpty(decision.VerificationReference), decision.RequesterIdentityVerified,
		nullIfEmpty(decision.RequesterIdentityMethod)); err != nil {
		return domain.CompanyRegistrationReview{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO auth_company_registration_review_events
		(request_id, reviewer_id, decision, reason, verification_source, verification_reference,
		 requester_identity_verified, requester_identity_method)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, requestID, reviewerID, decision.Decision, decision.Reason,
		nullIfEmpty(decision.VerificationSource), nullIfEmpty(decision.VerificationReference),
		decision.RequesterIdentityVerified, nullIfEmpty(decision.RequesterIdentityMethod)); err != nil {
		return domain.CompanyRegistrationReview{}, err
	}
	updated, err := readCompanyRegistrationReview(ctx, tx, requestID, false)
	if err != nil {
		return domain.CompanyRegistrationReview{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.CompanyRegistrationReview{}, err
	}
	return updated.domain(), nil
}

func uuidString(value pgtype.UUID) string {
	return value.String()
}

func nullIfEmpty(value string) any {
	if value == "" {
		return nil
	}
	return value
}
