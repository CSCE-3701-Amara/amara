package main

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/integration/meetings"
	invwdatabase "github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
)

func bookInterviews(ctx context.Context, logger *slog.Logger, repo *invwdatabase.InterviewRepository, google *meetings.Google) {
	schedule := func(ctx context.Context, connection invwdatabase.GoogleConnection, id string, emails []string, title string, start, end time.Time) (string, string, error) {
		if google == nil {
			return "", "", errors.New("google calendar is not configured")
		}
		access, err := google.AccessToken(ctx, connection.EncryptedRefreshToken)
		if err != nil {
			return "", "", err
		}
		meeting, err := google.BookInterview(ctx, access, id, title, start, end, emails)
		if errors.Is(err, meetings.ErrCalendarSlotBusy) {
			return "", "", invwdatabase.ErrInterviewAlternateSlot
		}
		return meeting.EventID, meeting.JoinURL, err
	}

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		worked, err := repo.ProcessNextBooking(ctx, schedule)
		if err != nil && ctx.Err() == nil {
			logger.Error("live interview booking failed", "error", err)
		}
		if worked && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
