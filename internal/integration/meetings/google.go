// Package meetings integrates interview scheduling with external meeting providers.
package meetings

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	googleAuthURL               = "https://accounts.google.com/o/oauth2/v2/auth"
	googleOAuthExchangeEndpoint = "https://oauth2.googleapis.com/token"
	googleAPIURL                = "https://www.googleapis.com/calendar/v3"
	googleScope                 = "https://www.googleapis.com/auth/calendar.events https://www.googleapis.com/auth/calendar.freebusy https://www.googleapis.com/auth/userinfo.email"
	googleMeetReadyTimeout      = 8 * time.Second
	googleMeetPollInterval      = 200 * time.Millisecond
	googleMeetPollMaxInterval   = time.Second
)

type GoogleConfig struct {
	ClientID, ClientSecret, RedirectURL string
	TokenKey                            []byte
	HTTPClient                          *http.Client
}

type Google struct {
	config      GoogleConfig
	aead        cipher.AEAD
	calendarURL string
}

type Tokens struct {
	AccessToken  string
	RefreshToken string
	ExpiresAt    time.Time
}

type Meeting struct {
	EventID string `json:"id"`
	JoinURL string `json:"hangoutLink"`
}

type calendarEvent struct {
	EventID        string `json:"id"`
	JoinURL        string `json:"hangoutLink"`
	Start          point  `json:"start"`
	End            point  `json:"end"`
	ConferenceData struct {
		CreateRequest struct {
			Status struct {
				Code string `json:"statusCode"`
			} `json:"status"`
		} `json:"createRequest"`
		EntryPoints []struct {
			Type string `json:"entryPointType"`
			URI  string `json:"uri"`
		} `json:"entryPoints"`
	} `json:"conferenceData"`
}

func (event calendarEvent) meeting() Meeting {
	joinURL := event.JoinURL
	if joinURL == "" {
		for _, entryPoint := range event.ConferenceData.EntryPoints {
			if entryPoint.Type == "video" && entryPoint.URI != "" {
				joinURL = entryPoint.URI
				break
			}
		}
	}
	return Meeting{EventID: event.EventID, JoinURL: joinURL}
}

type eventRequest struct {
	ID                      string `json:"id,omitempty"`
	Summary                 string `json:"summary"`
	Description             string `json:"description"`
	Start                   point  `json:"start"`
	End                     point  `json:"end"`
	GuestsCanSeeOtherGuests bool   `json:"guestsCanSeeOtherGuests"`
	Attendees               []struct {
		Email string `json:"email"`
	} `json:"attendees,omitempty"`
	ConferenceData struct {
		CreateRequest struct {
			RequestID string `json:"requestId"`
			Solution  struct {
				Type string `json:"type"`
			} `json:"conferenceSolutionKey"`
		} `json:"createRequest"`
	} `json:"conferenceData"`
}

type point struct {
	DateTime string `json:"dateTime"`
	TimeZone string `json:"timeZone"`
}

func NewGoogle(config GoogleConfig) (*Google, error) {
	if config.ClientID == "" || config.ClientSecret == "" || config.RedirectURL == "" || len(config.TokenKey) != 32 {
		return nil, errors.New("Google Calendar requires client credentials, redirect URL, and a 32-byte token key")
	}
	block, err := aes.NewCipher(config.TokenKey)
	if err != nil {
		return nil, fmt.Errorf("create Google token cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create Google token authenticator: %w", err)
	}
	if config.HTTPClient == nil {
		config.HTTPClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &Google{config: config, aead: aead, calendarURL: googleAPIURL}, nil
}

func (g *Google) AuthorizationURL(state string) string {
	query := url.Values{
		"client_id": {g.config.ClientID}, "redirect_uri": {g.config.RedirectURL},
		"response_type": {"code"}, "scope": {googleScope}, "state": {state},
		"access_type": {"offline"}, "include_granted_scopes": {"true"}, "prompt": {"consent"},
	}
	return googleAuthURL + "?" + query.Encode()
}

func (g *Google) Exchange(ctx context.Context, code string) (Tokens, error) {
	form := url.Values{"code": {code}, "client_id": {g.config.ClientID}, "client_secret": {g.config.ClientSecret}, "redirect_uri": {g.config.RedirectURL}, "grant_type": {"authorization_code"}}
	var response tokenResponse
	if err := g.postForm(ctx, googleOAuthExchangeEndpoint, form, &response); err != nil {
		return Tokens{}, err
	}
	if response.RefreshToken == "" || response.AccessToken == "" {
		return Tokens{}, errors.New("Google did not return offline access credentials")
	}
	return Tokens{AccessToken: response.AccessToken, RefreshToken: response.RefreshToken, ExpiresAt: time.Now().Add(time.Duration(response.ExpiresIn) * time.Second)}, nil
}

func (g *Google) Refresh(ctx context.Context, refresh string) (Tokens, error) {
	form := url.Values{"refresh_token": {refresh}, "client_id": {g.config.ClientID}, "client_secret": {g.config.ClientSecret}, "grant_type": {"refresh_token"}}
	var response tokenResponse
	if err := g.postForm(ctx, googleOAuthExchangeEndpoint, form, &response); err != nil {
		return Tokens{}, err
	}
	return Tokens{AccessToken: response.AccessToken, RefreshToken: refresh, ExpiresAt: time.Now().Add(time.Duration(response.ExpiresIn) * time.Second)}, nil
}

func (g *Google) Email(ctx context.Context, access string) (string, error) {
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://openidconnect.googleapis.com/v1/userinfo", nil)
	request.Header.Set("Authorization", "Bearer "+access)
	var result struct {
		Email    string `json:"email"`
		Verified bool   `json:"email_verified"`
	}
	if err := g.doJSON(request, &result); err != nil {
		return "", err
	}
	if !result.Verified || result.Email == "" {
		return "", errors.New("Google account did not provide a verified email")
	}
	return strings.ToLower(result.Email), nil
}

func (g *Google) Encrypt(value string) (string, error) {
	if value == "" {
		return "", errors.New("cannot encrypt an empty Google token")
	}
	nonce := make([]byte, g.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := g.aead.Seal(nonce, nonce, []byte(value), []byte("amara-google-refresh-v1"))
	return base64.RawStdEncoding.EncodeToString(sealed), nil
}

func (g *Google) Decrypt(value string) (string, error) {
	sealed, err := base64.RawStdEncoding.DecodeString(value)
	if err != nil || len(sealed) < g.aead.NonceSize() {
		return "", errors.New("invalid encrypted Google token")
	}
	nonce, ciphertext := sealed[:g.aead.NonceSize()], sealed[g.aead.NonceSize():]
	plain, err := g.aead.Open(nil, nonce, ciphertext, []byte("amara-google-refresh-v1"))
	if err != nil {
		return "", errors.New("cannot decrypt Google token")
	}
	return string(plain), nil
}

func (g *Google) AccessToken(ctx context.Context, encryptedRefresh string) (string, error) {
	refresh, err := g.Decrypt(encryptedRefresh)
	if err != nil {
		return "", err
	}
	tokens, err := g.Refresh(ctx, refresh)
	if err != nil {
		return "", err
	}
	return tokens.AccessToken, nil
}

func stableGoogleEventID(requestID string) string {
	stableID := sha256.Sum256([]byte(requestID))
	return hex.EncodeToString(stableID[:16])
}

func (g *Google) CreateMeeting(ctx context.Context, access, requestID, title, description string, start, end time.Time, attendees []string) (Meeting, error) {
	return g.createMeeting(ctx, access, requestID, title, description, start, end, attendees, "all")
}

func (g *Google) createMeeting(ctx context.Context, access, requestID, title, description string, start, end time.Time, attendees []string, sendUpdates string) (Meeting, error) {
	eventID := stableGoogleEventID(requestID)
	body := eventRequest{ID: eventID, Summary: title, Description: description, Start: point{DateTime: start.UTC().Format(time.RFC3339), TimeZone: "UTC"}, End: point{DateTime: end.UTC().Format(time.RFC3339), TimeZone: "UTC"}}
	body.ConferenceData.CreateRequest.RequestID = requestID
	body.ConferenceData.CreateRequest.Solution.Type = "hangoutsMeet"
	for _, email := range attendees {
		body.Attendees = append(body.Attendees, struct {
			Email string `json:"email"`
		}{Email: email})
	}
	payload, _ := json.Marshal(body)
	endpoint := g.calendarURL + "/calendars/primary/events?conferenceDataVersion=1&sendUpdates=" + sendUpdates
	request, _ := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	request.Header.Set("Authorization", "Bearer "+access)
	request.Header.Set("Content-Type", "application/json")
	var event calendarEvent
	if err := g.doJSON(request, &event); err != nil {
		var statusErr *googleStatusError
		if !errors.As(err, &statusErr) || statusErr.code != http.StatusConflict {
			return Meeting{}, err
		}
		// The insert may have succeeded before the caller lost its response or
		// its database transaction failed. Recover the stable event and align it
		// to the requested slot instead of creating another calendar event.
		meeting, err := g.recoverMeeting(ctx, access, eventID, start, end)
		if err != nil {
			return Meeting{}, err
		}
		return meeting, nil
	}
	return g.waitForMeet(ctx, access, event)
}

func (g *Google) waitForMeet(ctx context.Context, access string, event calendarEvent) (Meeting, error) {
	meeting := event.meeting()
	if meeting.EventID == "" {
		return Meeting{}, errors.New("Google Calendar created an event without an ID")
	}
	if meeting.JoinURL != "" {
		return meeting, nil
	}
	if strings.EqualFold(event.ConferenceData.CreateRequest.Status.Code, "failure") {
		return Meeting{}, errors.New("Google Calendar could not create a Meet conference")
	}

	pollCtx, cancel := context.WithTimeout(ctx, googleMeetReadyTimeout)
	defer cancel()
	interval := googleMeetPollInterval
	for {
		timer := time.NewTimer(interval)
		select {
		case <-pollCtx.Done():
			timer.Stop()
			return Meeting{}, fmt.Errorf("Google Meet link was not ready before timeout: %w", pollCtx.Err())
		case <-timer.C:
		}

		latest, err := g.getCalendarEvent(pollCtx, access, meeting.EventID)
		if err != nil {
			return Meeting{}, err
		}
		meeting = latest.meeting()
		if meeting.EventID == "" {
			return Meeting{}, errors.New("Google Calendar returned an event without an ID")
		}
		if meeting.JoinURL != "" {
			return meeting, nil
		}
		if strings.EqualFold(latest.ConferenceData.CreateRequest.Status.Code, "failure") {
			return Meeting{}, errors.New("Google Calendar could not create a Meet conference")
		}
		interval *= 2
		if interval > googleMeetPollMaxInterval {
			interval = googleMeetPollMaxInterval
		}
	}
}

func (g *Google) UpdateMeeting(ctx context.Context, access, eventID string, start, end time.Time) error {
	return g.patchCalendarEvent(ctx, access, eventID, "all", eventTimes(start, end), &calendarEvent{})
}

func eventTimes(start, end time.Time) map[string]any {
	return map[string]any{"start": point{DateTime: start.UTC().Format(time.RFC3339), TimeZone: "UTC"}, "end": point{DateTime: end.UTC().Format(time.RFC3339), TimeZone: "UTC"}}
}

func (g *Google) patchCalendarEvent(ctx context.Context, access, eventID, sendUpdates string, values map[string]any, output *calendarEvent) error {
	body, _ := json.Marshal(values)
	request, _ := http.NewRequestWithContext(ctx, http.MethodPatch, g.calendarURL+"/calendars/primary/events/"+url.PathEscape(eventID)+"?conferenceDataVersion=1&sendUpdates="+sendUpdates, bytes.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+access)
	request.Header.Set("Content-Type", "application/json")
	return g.doJSON(request, output)
}

func (g *Google) getCalendarEvent(ctx context.Context, access, eventID string) (calendarEvent, error) {
	endpoint := g.calendarURL + "/calendars/primary/events/" + url.PathEscape(eventID)
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	request.Header.Set("Authorization", "Bearer "+access)
	var event calendarEvent
	if err := g.doJSON(request, &event); err != nil {
		return calendarEvent{}, err
	}
	return event, nil
}

func (g *Google) recoverMeeting(ctx context.Context, access, eventID string, requestedStart, requestedEnd time.Time) (Meeting, error) {
	event, err := g.getCalendarEvent(ctx, access, eventID)
	if err != nil {
		return Meeting{}, err
	}
	meeting, err := g.waitForMeet(ctx, access, event)
	if err != nil {
		return Meeting{}, err
	}
	if err := g.UpdateMeeting(ctx, access, eventID, requestedStart, requestedEnd); err != nil {
		return Meeting{}, err
	}
	return meeting, nil
}

func (g *Google) FreeBusy(ctx context.Context, access string, calendars []string, start, end time.Time) (map[string][]busyPeriod, error) {
	items := make([]map[string]string, 0, len(calendars))
	for _, calendar := range calendars {
		items = append(items, map[string]string{"id": calendar})
	}
	body, _ := json.Marshal(map[string]any{"timeMin": start.Format(time.RFC3339), "timeMax": end.Format(time.RFC3339), "items": items})
	request, _ := http.NewRequestWithContext(ctx, http.MethodPost, g.calendarURL+"/freeBusy", bytes.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+access)
	request.Header.Set("Content-Type", "application/json")
	var response struct {
		Calendars map[string]struct {
			Busy []busyPeriod `json:"busy"`
		} `json:"calendars"`
	}
	if err := g.doJSON(request, &response); err != nil {
		return nil, err
	}
	result := make(map[string][]busyPeriod, len(response.Calendars))
	for email, calendar := range response.Calendars {
		result[email] = calendar.Busy
	}
	return result, nil
}

type busyPeriod struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}
type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
}

type googleStatusError struct {
	code int
}

func (e *googleStatusError) Error() string {
	return fmt.Sprintf("Google request returned HTTP %d", e.code)
}

func (g *Google) postForm(ctx context.Context, endpoint string, form url.Values, output any) error {
	request, _ := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return g.doJSON(request, output)
}

func (g *Google) doJSON(request *http.Request, output any) error {
	// All request URLs in this adapter use fixed Google endpoints; caller data is only sent as request content.
	// #nosec G704
	response, err := g.config.HTTPClient.Do(request)
	if err != nil {
		return fmt.Errorf("Google request failed: %w", err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return &googleStatusError{code: response.StatusCode}
	}
	if err := json.Unmarshal(data, output); err != nil {
		return fmt.Errorf("decode Google response: %w", err)
	}
	return nil
}
