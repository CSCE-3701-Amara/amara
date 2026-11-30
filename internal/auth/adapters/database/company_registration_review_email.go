package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/CSCE-3701-Amara/amara/internal/auth/adapters/database/sqlc"
)

type CompanyRegistrationReviewSender interface {
	SendCompanyRegistrationReview(ctx context.Context, recipient, decision, reason string) error
}

func (r *RegistrationRepository) SendNextCompanyRegistrationReview(ctx context.Context, sender CompanyRegistrationReviewSender) (bool, error) {
	event, err := r.queries.ClaimCompanyRegistrationReviewEmail(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("claim company registration review email: %w", err)
	}

	sendErr := sender.SendCompanyRegistrationReview(ctx, event.Email, event.Decision, event.Reason)
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if sendErr != nil {
		exponent := min(event.NotificationAttempts-1, 6)
		delay := min(int32(60), int32(1)<<exponent)
		_, retryErr := r.queries.RetryCompanyRegistrationReviewEmail(finish, sqlc.RetryCompanyRegistrationReviewEmailParams{
			EventID: event.ID, Attempt: event.NotificationAttempts, DelayMinutes: delay,
		})
		return true, fmt.Errorf("send company registration review email for event %d: %w", event.ID, errors.Join(sendErr, retryErr))
	}

	completed, err := r.queries.CompleteCompanyRegistrationReviewEmail(finish, sqlc.CompleteCompanyRegistrationReviewEmailParams{
		EventID: event.ID, Attempt: event.NotificationAttempts,
	})
	if err != nil {
		return true, fmt.Errorf("record company registration review email delivery for event %d: %w", event.ID, err)
	}
	if completed == 0 {
		return true, fmt.Errorf("company registration review email claim expired for event %d", event.ID)
	}
	return true, nil
}
