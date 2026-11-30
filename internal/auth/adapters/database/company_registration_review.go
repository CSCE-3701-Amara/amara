package database

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/CSCE-3701-Amara/amara/internal/auth/adapters/database/sqlc"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
)

func (r *RegistrationRepository) ListCompanyRegistrationReviews(ctx context.Context, status string, limit int32, offset int64) (domain.CompanyRegistrationPage, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return domain.CompanyRegistrationPage{}, err
	}
	defer tx.Rollback(ctx)
	queries := r.queries.WithTx(tx)
	total, err := queries.CountCompanyRegistrationReviews(ctx, status)
	if err != nil {
		return domain.CompanyRegistrationPage{}, err
	}
	rows, err := queries.ListCompanyRegistrationReviews(ctx, sqlc.ListCompanyRegistrationReviewsParams{
		Status: status, PageLimit: limit, PageOffset: offset,
	})
	if err != nil {
		return domain.CompanyRegistrationPage{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.CompanyRegistrationPage{}, err
	}
	reviews := make([]domain.CompanyRegistrationReview, 0, len(rows))
	for _, row := range rows {
		reviews = append(reviews, companyRegistrationReview(sqlc.GetCompanyRegistrationReviewRow(row)))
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
	row, err := r.queries.GetCompanyRegistrationReview(ctx, requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CompanyRegistrationReview{}, domain.ErrCompanyRegistrationNotFound
	}
	if err != nil {
		return domain.CompanyRegistrationReview{}, err
	}
	return companyRegistrationReview(row), nil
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
	row, err := queries.LockCompanyRegistrationReview(ctx, requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CompanyRegistrationReview{}, domain.ErrCompanyRegistrationNotFound
	}
	if err != nil {
		return domain.CompanyRegistrationReview{}, err
	}
	lastReview, err := queries.LatestCompanyRegistrationReviewEvent(ctx, requestID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return domain.CompanyRegistrationReview{}, err
	}
	if err == nil && lastReview.ReviewerID == reviewerID && lastReview.Decision == decision.Decision && lastReview.Reason == decision.Reason {
		return companyRegistrationReview(sqlc.GetCompanyRegistrationReviewRow(row)), nil
	}
	if row.Status != domain.PendingReview {
		return domain.CompanyRegistrationReview{}, domain.ErrCompanyRegistrationReviewed
	}
	var status string
	switch decision.Decision {
	case domain.ApproveCompanyRegistration:
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended(lower(btrim($1)), 0))`, row.Email); err != nil {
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
	if err := queries.RecordCompanyRegistrationReview(ctx, sqlc.RecordCompanyRegistrationReviewParams{
		RequestID: requestID, Status: status, Reason: decision.Reason,
	}); err != nil {
		return domain.CompanyRegistrationReview{}, err
	}
	if err := queries.AddCompanyRegistrationReviewEvent(ctx, sqlc.AddCompanyRegistrationReviewEventParams{
		RequestID: requestID, ReviewerID: reviewerID, Decision: decision.Decision, Reason: decision.Reason,
	}); err != nil {
		return domain.CompanyRegistrationReview{}, err
	}
	updated, err := queries.GetCompanyRegistrationReview(ctx, requestID)
	if err != nil {
		return domain.CompanyRegistrationReview{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.CompanyRegistrationReview{}, err
	}
	return companyRegistrationReview(updated), nil
}

func companyRegistrationReview(row sqlc.GetCompanyRegistrationReviewRow) domain.CompanyRegistrationReview {
	review := domain.CompanyRegistrationReview{
		ID: row.ID.String(), CompanyName: row.CompanyName, RegistrationNumber: row.RegistrationNumber,
		Email: row.Email, Status: row.Status, CreatedAt: row.CreatedAt.Time.UTC(),
	}
	if row.RequesterName.Valid {
		review.RequesterName = &row.RequesterName.String
	}
	if row.ReviewedAt.Valid {
		reviewedAt := row.ReviewedAt.Time.UTC()
		review.ReviewedAt = &reviewedAt
	}
	if row.ReviewReason.Valid {
		review.ReviewReason = &row.ReviewReason.String
	}
	return review
}
