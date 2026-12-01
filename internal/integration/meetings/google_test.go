package meetings

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func testGoogle(t *testing.T, client *http.Client) *Google {
	t.Helper()
	key := make([]byte, 32)
	provider, err := NewGoogle(GoogleConfig{ClientID: "client", ClientSecret: "secret", RedirectURL: "https://api.test/v1/google-calendar/callback", TokenKey: key, HTTPClient: client})
	if err != nil {
		t.Fatal(err)
	}
	return provider
}

func TestGoogleRefreshTokensAreAuthenticatedEncrypted(t *testing.T) {
	provider := testGoogle(t, nil)
	ciphertext, err := provider.Encrypt("refresh-secret")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(ciphertext, "refresh-secret") {
		t.Fatal("refresh token was stored in plaintext")
	}
	plain, err := provider.Decrypt(ciphertext)
	if err != nil || plain != "refresh-secret" {
		t.Fatalf("decrypt = %q, %v", plain, err)
	}
	encoded, _ := base64.RawStdEncoding.DecodeString(ciphertext)
	encoded[len(encoded)-1] ^= 0xff
	if _, err := provider.Decrypt(base64.RawStdEncoding.EncodeToString(encoded)); err == nil {
		t.Fatal("tampered ciphertext was accepted")
	}
}

func TestGoogleAuthorizationRequestsOfflineAccessAndLimitedScopes(t *testing.T) {
	provider := testGoogle(t, nil)
	parsed, err := url.Parse(provider.AuthorizationURL("csrf-state"))
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	if query.Get("state") != "csrf-state" || query.Get("access_type") != "offline" || query.Get("response_type") != "code" {
		t.Fatalf("OAuth parameters = %v", query)
	}
	if !strings.Contains(query.Get("scope"), "calendar.events") || !strings.Contains(query.Get("scope"), "calendar.freebusy") {
		t.Fatalf("Calendar scopes missing: %s", query.Get("scope"))
	}
}

func TestGoogleCreateMeetingRequestsMeetAndInvitesAttendees(t *testing.T) {
	var received eventRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/calendar/v3/calendars/primary/events" || r.URL.Query().Get("conferenceDataVersion") != "1" || r.URL.Query().Get("sendUpdates") != "all" {
			t.Errorf("unexpected request: %s %s?%s", r.Method, r.URL.Path, r.URL.RawQuery)
		}
		if r.Header.Get("Authorization") != "Bearer access" {
			t.Errorf("authorization header not set")
		}
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"event-1","hangoutLink":"https://meet.google.com/abc-defg-hij"}`))
	}))
	defer server.Close()
	provider := testGoogle(t, server.Client())
	provider.calendarURL = server.URL + "/calendar/v3"
	meeting, err := provider.CreateMeeting(context.Background(), "access", "request-1", "Interview", "AMARA interview", time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), time.Date(2026, 12, 1, 11, 0, 0, 0, time.UTC), []string{"candidate@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	if meeting.EventID != "event-1" || meeting.JoinURL != "https://meet.google.com/abc-defg-hij" {
		t.Fatalf("meeting = %+v", meeting)
	}
	if received.ConferenceData.CreateRequest.Solution.Type != "hangoutsMeet" || received.ConferenceData.CreateRequest.RequestID != "request-1" || len(received.Attendees) != 1 || received.Attendees[0].Email != "candidate@example.test" || received.GuestsCanSeeOtherGuests {
		t.Fatalf("Google event request = %+v", received)
	}
	wantStableID := sha256.Sum256([]byte("request-1"))
	if received.ID != hex.EncodeToString(wantStableID[:16]) {
		t.Fatalf("event id = %q, want a deterministic id", received.ID)
	}
}

func TestGoogleCreateMeetingRecoversAnExistingStableEvent(t *testing.T) {
	stable := sha256.Sum256([]byte("interview-123"))
	wantID := hex.EncodeToString(stable[:16])
	seen := make(map[string]bool)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen[r.Method] = true
		switch r.Method {
		case http.MethodPost:
			if r.URL.Query().Get("sendUpdates") != "all" {
				t.Errorf("insert did not request invitations")
			}
			http.Error(w, `{"error":"duplicate"}`, http.StatusConflict)
		case http.MethodGet:
			if r.URL.Path != "/calendar/v3/calendars/primary/events/"+wantID {
				t.Errorf("recovery requested wrong event: %s", r.URL.Path)
			}
			_, _ = w.Write([]byte(`{"id":"` + wantID + `","hangoutLink":"https://meet.google.com/abc-defg-hij"}`))
		case http.MethodPatch:
			if r.URL.Query().Get("sendUpdates") != "all" {
				t.Errorf("recovery did not notify event attendees")
			}
			_, _ = w.Write([]byte(`{"id":"` + wantID + `"}`))
		default:
			t.Errorf("unexpected method %s", r.Method)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	provider := testGoogle(t, server.Client())
	provider.calendarURL = server.URL + "/calendar/v3"
	meeting, err := provider.CreateMeeting(context.Background(), "access", "interview-123", "Interview", "AMARA interview", time.Now().Add(time.Hour), time.Now().Add(2*time.Hour), nil)
	if err != nil {
		t.Fatal(err)
	}
	if meeting.EventID != wantID || meeting.JoinURL == "" || !seen[http.MethodPost] || !seen[http.MethodGet] || !seen[http.MethodPatch] {
		t.Fatalf("recovered meeting=%+v methods=%v", meeting, seen)
	}
}

func TestGoogleFreeBusyReadsRequestedCalendarConflicts(t *testing.T) {
	start := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/calendar/v3/freeBusy" {
			t.Errorf("unexpected FreeBusy request: %s %s", r.Method, r.URL.Path)
		}
		var body struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Items) != 1 || body.Items[0].ID != "primary" {
			t.Errorf("unexpected FreeBusy calendars: %+v (%v)", body.Items, err)
		}
		_, _ = w.Write([]byte(`{"calendars":{"primary":{"busy":[{"start":"2026-12-01T10:15:00Z","end":"2026-12-01T10:45:00Z"}]}}}`))
	}))
	defer server.Close()
	provider := testGoogle(t, server.Client())
	provider.calendarURL = server.URL + "/calendar/v3"
	busy, err := provider.FreeBusy(context.Background(), "access", []string{"primary"}, start, end)
	if err != nil || len(busy["primary"]) != 1 || !busy["primary"][0].Start.Before(end) || !busy["primary"][0].End.After(start) {
		t.Fatalf("FreeBusy conflicts = %+v, %v", busy, err)
	}
}
