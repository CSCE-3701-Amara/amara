package meetings

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestBookInterviewWaitsForMeetBeforeInvitingParticipants(t *testing.T) {
	start := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	end := start.Add(30 * time.Minute)
	created, ready, invited := false, false, false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer access" {
			t.Error("missing access token")
		}
		switch {
		case r.Method == http.MethodGet && !created:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{}`))
		case r.URL.Path == "/freeBusy":
			_, _ = w.Write([]byte(`{"calendars":{"primary":{"busy":[]}}}`))
		case r.Method == http.MethodPost:
			var body eventRequest
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if body.ConferenceData.CreateRequest.Solution.Type != "hangoutsMeet" || len(body.Attendees) != 0 || r.URL.Query().Get("sendUpdates") != "none" {
				t.Errorf("invalid conference creation: %+v", body)
			}
			created = true
			_, _ = w.Write([]byte(`{"id":"event","conferenceData":{"createRequest":{"status":{"statusCode":"pending"}}}}`))
		case r.Method == http.MethodGet:
			ready = true
			_, _ = w.Write([]byte(`{"id":"event","conferenceData":{"entryPoints":[{"entryPointType":"video","uri":"https://meet.google.com/abc-defg-hij"}]}}`))
		case r.Method == http.MethodPatch:
			if !ready {
				t.Error("invited participants before conference was ready")
			}
			var body struct {
				Attendees []struct {
					Email string `json:"email"`
				} `json:"attendees"`
				GuestsCanSeeOtherGuests bool `json:"guestsCanSeeOtherGuests"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if len(body.Attendees) != 2 || body.GuestsCanSeeOtherGuests || r.URL.Query().Get("sendUpdates") != "all" {
				t.Errorf("invalid invitations: %+v", body)
			}
			invited = true
			_, _ = w.Write([]byte(`{"id":"event"}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			w.WriteHeader(500)
		}
	}))
	defer server.Close()
	provider, err := NewGoogle(GoogleConfig{ClientID: "id", ClientSecret: "secret", RedirectURL: "http://localhost/callback", TokenKey: make([]byte, 32), HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	provider.calendarURL = server.URL
	meeting, err := provider.BookInterview(context.Background(), "access", "interview", "Interview", start, end, []string{"candidate@example.test", "staff@example.test", "CANDIDATE@example.test"})
	if err != nil || meeting.JoinURL != "https://meet.google.com/abc-defg-hij" || !invited {
		t.Fatalf("booking=%+v invited=%v err=%v", meeting, invited, err)
	}
}
