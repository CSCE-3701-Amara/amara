package database

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type interviewBookingRequest struct {
	id, organizerID, organizerType string
	attempts                       int
	createdAt                      time.Time
}

func existingInterviewBooking(ctx context.Context, tx pgx.Tx, id string, slot InterviewSlot) (bool, error) {
	var prior InterviewSlot
	var outcome string
	err := tx.QueryRow(ctx, `SELECT start_at,end_at,coalesce(outcome,'')
		FROM interview_booking_requests WHERE interview_id=$1::uuid
		ORDER BY created_at DESC, id DESC LIMIT 1`, id).Scan(&prior.StartAt, &prior.EndAt, &outcome)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	sameSlot := slot.StartAt.Equal(prior.StartAt) && slot.EndAt.Equal(prior.EndAt)
	switch {
	case outcome == "" && sameSlot:
		return true, nil
	case outcome == "":
		return false, ErrInterviewBookingPending
	case outcome == "choose_another_slot" && sameSlot:
		return false, ErrInterviewAlternateSlot
	default:
		return false, nil
	}
}

func getDueInterviewBooking(ctx context.Context, tx pgx.Tx, id string) (interviewBookingRequest, error) {
	var request interviewBookingRequest
	err := tx.QueryRow(ctx, `SELECT id::text,organizer_account_id::text,organizer_account_type,attempt_count,created_at
		FROM interview_booking_requests WHERE id=$1::uuid AND finished_at IS NULL
		AND next_attempt_at<=statement_timestamp() FOR UPDATE`, id).
		Scan(&request.id, &request.organizerID, &request.organizerType, &request.attempts, &request.createdAt)
	return request, err
}

func finishInterviewBooking(ctx context.Context, tx pgx.Tx, id, outcome string) error {
	if _, err := tx.Exec(ctx, `UPDATE interview_booking_requests
		SET finished_at=statement_timestamp(),outcome=$2,
		    attempt_count=attempt_count+CASE WHEN $2='confirmed' THEN 1 ELSE 0 END
		WHERE id=$1::uuid`, id, outcome); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func failInterviewBooking(ctx context.Context, tx pgx.Tx, interviewID string, request interviewBookingRequest, retry bool) error {
	retryAfter := [...]time.Duration{time.Minute, 4 * time.Minute, 9 * time.Minute}
	if retry && request.attempts < len(retryAfter) {
		next := request.createdAt.Add(retryAfter[request.attempts])
		if _, err := tx.Exec(ctx, `UPDATE interview_booking_requests SET
			attempt_count=attempt_count+1,next_attempt_at=least($2::timestamptz,start_at)
			WHERE id=$1::uuid`, request.id, next); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	if _, err := tx.Exec(ctx, `UPDATE interview_booking_requests SET
		attempt_count=attempt_count+1 WHERE id=$1::uuid`, request.id); err != nil {
		return err
	}
	if err := enqueueInterviewParticipantNoticeWithRevision(ctx, tx, interviewID, request.id,
		"interview.choose_another_slot", "Choose another interview time",
		"The selected interview time could not be confirmed. The candidate can choose another offered time in AMARA."); err != nil {
		return err
	}
	return finishInterviewBooking(ctx, tx, request.id, "choose_another_slot")
}

// ProcessNextBooking serializes attempts with the interview row lock, so multiple
// workers can inspect the same due request and only one can attempt it.
func (r *InterviewRepository) ProcessNextBooking(ctx context.Context, schedule func(context.Context, GoogleConnection, string, []string, string, time.Time, time.Time) (string, string, error)) (bool, error) {
	var requestID, id, candidate string
	var slot InterviewSlot
	err := r.pool.QueryRow(ctx, `SELECT id::text,interview_id::text,candidate_id::text,start_at,end_at
		FROM interview_booking_requests WHERE finished_at IS NULL AND next_attempt_at<=statement_timestamp()
		ORDER BY next_attempt_at,id LIMIT 1`).Scan(&requestID, &id, &candidate, &slot.StartAt, &slot.EndAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_, err = r.confirmInterview(ctx, id, candidate, slot, requestID, func(connection GoogleConnection, emails []string, title string, start, end time.Time) (string, string, error) {
		providerContext, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return schedule(providerContext, connection, id, emails, title, start, end)
	})
	return true, err
}
