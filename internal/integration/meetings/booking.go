package meetings

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"
)

var ErrCalendarSlotBusy = errors.New("organizer calendar is busy for the selected slot")

// BookInterview recovers the deterministic event before checking availability
// so a pending conference can never block its own retry.
func (g *Google) BookInterview(ctx context.Context, access, interviewID, title string, start, end time.Time, emails []string) (Meeting, error) {
	eventID := stableGoogleEventID(interviewID)
	event, err := g.getCalendarEvent(ctx, access, eventID)
	var statusErr *googleStatusError
	if err != nil && (!errors.As(err, &statusErr) || statusErr.code != http.StatusNotFound) {
		return Meeting{}, err
	}
	eventStart, _ := time.Parse(time.RFC3339, event.Start.DateTime)
	eventEnd, _ := time.Parse(time.RFC3339, event.End.DateTime)
	sameSlot := eventStart.Equal(start) && eventEnd.Equal(end)
	if !sameSlot {
		busy, err := g.FreeBusy(ctx, access, []string{"primary"}, start, end)
		if err != nil {
			return Meeting{}, err
		}
		for _, periods := range busy {
			for _, period := range periods {
				if period.Start.Before(end) && period.End.After(start) {
					return Meeting{}, ErrCalendarSlotBusy
				}
			}
		}
	}
	var meeting Meeting
	if event.EventID == "" {
		meeting, err = g.createMeeting(ctx, access, interviewID, title, "AMARA interview", start, end, nil, "none")
	} else {
		values := make(map[string]any)
		if !sameSlot {
			values = eventTimes(start, end)
		}
		if strings.EqualFold(event.ConferenceData.CreateRequest.Status.Code, "failure") {
			var nonce [16]byte
			if _, err := rand.Read(nonce[:]); err != nil {
				return Meeting{}, err
			}
			values["conferenceData"] = map[string]any{"createRequest": map[string]any{
				"requestId": hex.EncodeToString(nonce[:]), "conferenceSolutionKey": map[string]string{"type": "hangoutsMeet"},
			}}
		}
		if len(values) != 0 {
			if err := g.patchCalendarEvent(ctx, access, eventID, "none", values, &event); err != nil {
				return Meeting{}, err
			}
		}
		meeting, err = g.waitForMeet(ctx, access, event)
	}
	if err != nil {
		return Meeting{}, err
	}
	attendees := make([]map[string]string, 0, len(emails))
	seen := make(map[string]bool, len(emails))
	for _, email := range emails {
		key := strings.ToLower(strings.TrimSpace(email))
		if !seen[key] {
			attendees = append(attendees, map[string]string{"email": strings.TrimSpace(email)})
			seen[key] = true
		}
	}
	if err := g.patchCalendarEvent(ctx, access, meeting.EventID, "all", map[string]any{
		"attendees": attendees, "guestsCanSeeOtherGuests": false,
	}, &calendarEvent{}); err != nil {
		return Meeting{}, err
	}
	return meeting, nil
}
