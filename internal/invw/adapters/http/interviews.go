package http

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	nethttp "net/http"
	"os"
	"strings"
	"time"

	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	authports "github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/CSCE-3701-Amara/amara/internal/integration/meetings"
	"github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
	"github.com/gin-gonic/gin"
)

type InterviewHandler struct {
	repo     *database.InterviewRepository
	sessions authports.SessionValidator
	google   *meetings.Google
}

type InterviewEmailSender interface {
	SendInterviewNotification(context.Context, string, string, string) error
}

var ErrInterviewCalendarSlotBusy = errors.New("organizer calendar is busy for the selected slot")

func NewInterviewHandler(repo *database.InterviewRepository, sessions authports.SessionValidator, google *meetings.Google, _ InterviewEmailSender) *InterviewHandler {
	return &InterviewHandler{repo: repo, sessions: sessions, google: google}
}

func (h *InterviewHandler) RegisterRoutes(v1 *gin.RouterGroup) {
	auth := authhttp.AuthenticatedAuth(h.sessions)
	v1.GET("/interviews", auth, h.list)
	v1.GET("/applications/:application_id/interviews", auth, h.forApplication)
	v1.GET("/google-calendar/connect", auth, h.googleConnect)
	v1.GET("/google-calendar/callback", auth, h.googleCallback)
	v1.GET("/google-calendar/status", auth, h.googleStatus)
	v1.DELETE("/google-calendar/connection", auth, h.googleDisconnect)
	v1.GET("/interviews/:interviewId", auth, h.get)
	v1.GET("/interviews/:interviewId/rubric", auth, h.rubric)
	v1.GET("/interviews/:interviewId/assignments", authhttp.CompanyAuth(h.sessions, writeError), h.assignments)
	v1.GET("/interviews/:interviewId/availability", auth, h.availability)
	v1.PUT("/interviews/:interviewId/availability", auth, h.saveAvailability)
	v1.POST("/interviews/:interviewId/confirmation", auth, h.confirm)
	v1.POST("/interviews/:interviewId/reschedules", auth, h.reschedule)
	v1.GET("/interviews/:interviewId/feedback/me", auth, h.myFeedback)
	v1.PUT("/interviews/:interviewId/feedback/me", auth, h.saveFeedback(false))
	v1.POST("/interviews/:interviewId/feedback/me/submission", auth, h.saveFeedback(true))
	v1.POST("/interviews/:interviewId/assignments/:interviewerId/waiver", authhttp.CompanyAuth(h.sessions, writeError), h.waive)
}

func (h *InterviewHandler) forApplication(c *gin.Context) {
	application, ok := assessmentID(c, "application_id")
	if !ok {
		return
	}
	_, _, candidate, ok := h.identity(c)
	if !ok {
		return
	}
	if candidate == "" {
		writeError(c, 403, "forbidden", "Only the candidate can view their interview schedule.")
		return
	}
	result, err := h.repo.ForApplication(c.Request.Context(), application, candidate)
	writeInterviewResult(c, result, err)
}

func (h *InterviewHandler) googleConnect(c *gin.Context) {
	if h.google == nil {
		writeError(c, 503, "google_calendar_unconfigured", "Google Calendar is not configured for this environment.")
		return
	}
	company, interviewer, _, ok := h.identity(c)
	if !ok {
		return
	}
	id, kind := company, "company"
	if interviewer != "" {
		id, kind = interviewer, "interviewer"
	} else if company == "" {
		writeError(c, 403, "forbidden", "Only a company or interviewer can connect a calendar.")
		return
	}
	randomState := make([]byte, 32)
	if _, err := rand.Read(randomState); err != nil {
		writeError(c, 500, "oauth_unavailable", "Could not start Google authorization.")
		return
	}
	state := base64.RawURLEncoding.EncodeToString(randomState)
	hash := sha256.Sum256([]byte(state))
	if err := h.repo.PutOAuthState(c.Request.Context(), hash[:], id, kind); err != nil {
		writeInterviewResult(c, nil, err)
		return
	}
	c.Redirect(nethttp.StatusFound, h.google.AuthorizationURL(state))
}

func (h *InterviewHandler) googleCallback(c *gin.Context) {
	if h.google == nil {
		writeError(c, 503, "google_calendar_unconfigured", "Google Calendar is not configured for this environment.")
		return
	}
	state, code := c.Query("state"), c.Query("code")
	if state == "" || code == "" {
		writeError(c, 400, "invalid_google_callback", "Google authorization was cancelled or incomplete.")
		return
	}
	hash := sha256.Sum256([]byte(state))
	owner, err := h.repo.ConsumeOAuthState(c.Request.Context(), hash[:])
	if err != nil {
		writeError(c, 400, "invalid_google_state", "Google authorization expired. Start again.")
		return
	}
	company, interviewer, _, ok := h.identity(c)
	if !ok {
		return
	}
	if (owner.AccountType == "company" && owner.AccountID != company) ||
		(owner.AccountType == "interviewer" && owner.AccountID != interviewer) {
		writeError(c, 403, "google_account_owner_mismatch", "Reconnect the calendar from the account that started Google authorization.")
		return
	}
	tokens, err := h.google.Exchange(c.Request.Context(), code)
	if err != nil {
		writeError(c, 502, "google_authorization_failed", "Google account authorization failed.")
		return
	}
	email, err := h.google.Email(c.Request.Context(), tokens.AccessToken)
	if err != nil {
		writeError(c, 502, "google_authorization_failed", "Google did not return a verified account.")
		return
	}
	encrypted, err := h.google.Encrypt(tokens.RefreshToken)
	if err != nil {
		writeError(c, 500, "google_authorization_failed", "Google account could not be connected.")
		return
	}
	owner.Email, owner.EncryptedRefreshToken = email, encrypted
	if err := h.repo.SaveGoogleConnection(c.Request.Context(), owner); err != nil {
		writeInterviewResult(c, nil, err)
		return
	}
	base := strings.TrimRight(os.Getenv("WEB_APP_URL"), "/")
	if base == "" {
		base = "http://localhost:3000"
	}
	path := "/interviewer/availability?calendar=connected"
	if owner.AccountType == "company" {
		path = "/employer/interviews?calendar=connected"
	}
	c.Redirect(nethttp.StatusFound, base+path)
}

func (h *InterviewHandler) googleStatus(c *gin.Context) {
	if h.google == nil {
		c.JSON(200, gin.H{"configured": false, "connected": false})
		return
	}
	company, interviewer, _, ok := h.identity(c)
	if !ok {
		return
	}
	if company == "" && interviewer == "" {
		c.JSON(200, gin.H{"configured": true, "connected": false})
		return
	}
	id, kind := company, "company"
	if interviewer != "" {
		id, kind = interviewer, "interviewer"
	} else if company == "" {
		writeError(c, 403, "forbidden", "Only a company or interviewer can manage a calendar connection.")
		return
	}
	connection, err := h.repo.GetGoogleConnection(c.Request.Context(), id, kind)
	if errors.Is(err, database.ErrInterviewNotFound) {
		c.JSON(200, gin.H{"configured": true, "connected": false})
		return
	}
	if err != nil {
		writeInterviewResult(c, nil, err)
		return
	}
	c.JSON(200, gin.H{"configured": true, "connected": true, "email": connection.Email})
}

func (h *InterviewHandler) googleDisconnect(c *gin.Context) {
	company, interviewer, _, ok := h.identity(c)
	if !ok {
		return
	}
	id, kind := company, "company"
	if interviewer != "" {
		id, kind = interviewer, "interviewer"
	} else if company == "" {
		writeError(c, 403, "forbidden", "Only a company or interviewer can manage a calendar connection.")
		return
	}
	if err := h.repo.DeleteGoogleConnection(c.Request.Context(), id, kind); err != nil {
		writeInterviewResult(c, nil, err)
		return
	}
	c.Status(204)
}

func (h *InterviewHandler) identity(c *gin.Context) (company, interviewer, candidate string, ok bool) {
	id, ok := authhttp.Identity(c)
	if !ok {
		writeError(c, 401, "authentication_required", "Authentication is required.")
		return "", "", "", false
	}
	switch id.AccountType {
	case domain.AccountTypeCompany:
		company = id.CompanyID
	case domain.AccountTypeInterviewer:
		interviewer = id.AccountID
	case domain.AccountTypeCandidate:
		candidate = id.AccountID
	default:
		writeError(c, 403, "forbidden", "This account cannot access interviews.")
		return "", "", "", false
	}
	return company, interviewer, candidate, true
}
func (h *InterviewHandler) list(c *gin.Context) {
	company, interviewer, candidate, ok := h.identity(c)
	if !ok {
		return
	}
	limit := 20
	offset := 0
	if _, err := fmt.Sscan(c.DefaultQuery("limit", "20"), &limit); err != nil || limit < 1 || limit > 100 {
		writeError(c, 400, "invalid_pagination", "Limit must be between 1 and 100.")
		return
	}
	if _, err := fmt.Sscan(c.DefaultQuery("offset", "0"), &offset); err != nil || offset < 0 {
		writeError(c, 400, "invalid_pagination", "Offset must not be negative.")
		return
	}
	result, err := h.repo.List(c.Request.Context(), company, interviewer, candidate, limit, offset)
	writeInterviewResult(c, result, err)
}
func (h *InterviewHandler) get(c *gin.Context) {
	id, ok := assessmentID(c, "interviewId")
	if !ok {
		return
	}
	company, interviewer, candidate, ok := h.identity(c)
	if !ok {
		return
	}
	result, err := h.repo.Get(c.Request.Context(), id, company, interviewer, candidate)
	writeInterviewResult(c, result, err)
}
func (h *InterviewHandler) rubric(c *gin.Context) {
	id, ok := assessmentID(c, "interviewId")
	if !ok {
		return
	}
	company, interviewer, _, ok := h.identity(c)
	if !ok {
		return
	}
	if interviewer == "" && company == "" {
		writeError(c, 403, "forbidden", "Only interview staff can view this rubric.")
		return
	}
	result, err := h.repo.Rubric(c.Request.Context(), id, company, interviewer)
	writeInterviewResult(c, result, err)
}

func (h *InterviewHandler) assignments(c *gin.Context) {
	id, ok := assessmentID(c, "interviewId")
	if !ok {
		return
	}
	identity, _ := authhttp.Identity(c)
	result, err := h.repo.Assignments(c.Request.Context(), id, identity.CompanyID)
	writeInterviewResult(c, result, err)
}
func (h *InterviewHandler) availability(c *gin.Context) {
	id, ok := assessmentID(c, "interviewId")
	if !ok {
		return
	}
	company, interviewer, candidate, ok := h.identity(c)
	if !ok {
		return
	}
	result, err := h.repo.Availability(c.Request.Context(), id, company, interviewer, candidate)
	writeInterviewResult(c, result, err)
}
func (h *InterviewHandler) saveAvailability(c *gin.Context) {
	id, ok := assessmentID(c, "interviewId")
	if !ok {
		return
	}
	_, interviewer, _, ok := h.identity(c)
	if !ok {
		return
	}
	if interviewer == "" {
		writeError(c, 403, "forbidden", "Only an assigned interviewer can publish availability.")
		return
	}
	c.Request.Body = nethttp.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
	var body struct {
		Slots []database.InterviewSlot `json:"slots"`
	}
	if c.ShouldBindJSON(&body) != nil || body.Slots == nil {
		writeError(c, 400, "invalid_availability", "Supply a list of available time slots.")
		return
	}
	saved, err := h.repo.SaveAvailability(c.Request.Context(), id, interviewer, body.Slots)
	if err != nil {
		writeInterviewResult(c, nil, err)
		return
	}
	c.JSON(200, saved)
}

func (h *InterviewHandler) confirm(c *gin.Context) {
	if h.google == nil {
		writeError(c, 503, "google_calendar_unconfigured", "Google Calendar is not configured for this environment.")
		return
	}
	id, ok := assessmentID(c, "interviewId")
	if !ok {
		return
	}
	_, _, candidate, ok := h.identity(c)
	if !ok {
		return
	}
	if candidate == "" {
		writeError(c, 403, "forbidden", "Only the candidate can confirm this interview.")
		return
	}
	c.Request.Body = nethttp.MaxBytesReader(c.Writer, c.Request.Body, 4<<10)
	var body struct {
		Slot database.InterviewSlot `json:"slot"`
	}
	if c.ShouldBindJSON(&body) != nil || body.Slot.StartAt.IsZero() || !body.Slot.EndAt.After(body.Slot.StartAt) {
		writeError(c, 400, "invalid_interview_slot", "Choose a valid interview time.")
		return
	}
	result, err := h.repo.ConfirmWithGoogle(c.Request.Context(), id, candidate, body.Slot, func(connection database.GoogleConnection, attendees []string, title string, start, end time.Time) (string, string, error) {
		access, e := h.google.AccessToken(c.Request.Context(), connection.EncryptedRefreshToken)
		if e != nil {
			return "", "", e
		}
		busy, e := h.google.FreeBusy(c.Request.Context(), access, []string{"primary"}, start, end)
		if e != nil {
			return "", "", e
		}
		for _, periods := range busy {
			for _, period := range periods {
				if period.Start.Before(end) && period.End.After(start) {
					return "", "", ErrInterviewCalendarSlotBusy
				}
			}
		}
		meeting, e := h.google.CreateMeeting(c.Request.Context(), access, id, title, "AMARA interview", start, end, attendees)
		return meeting.EventID, meeting.JoinURL, e
	})
	if err != nil {
		if errors.Is(err, database.ErrInterviewConflict) {
			writeInterviewResult(c, nil, err)
		} else if errors.Is(err, database.ErrInterviewCalendarNotConnected) {
			writeError(c, 409, "calendar_connection_required", "Connect a Google Calendar for the hiring company or an assigned interviewer before booking.")
		} else if errors.Is(err, ErrInterviewCalendarSlotBusy) {
			writeError(c, 409, "calendar_slot_unavailable", "The event organizer is busy at that time. Choose another offered slot.")
		} else {
			writeError(c, 503, "meeting_provider_unavailable", "Google Calendar could not confirm the interview. No confirmation was saved.")
		}
		return
	}
	c.JSON(200, result)
}

func (h *InterviewHandler) reschedule(c *gin.Context) {
	if h.google == nil {
		writeError(c, 503, "google_calendar_unconfigured", "Google Calendar is not configured for this environment.")
		return
	}
	id, ok := assessmentID(c, "interviewId")
	if !ok {
		return
	}
	_, _, candidate, ok := h.identity(c)
	if !ok {
		return
	}
	if candidate == "" {
		writeError(c, 403, "forbidden", "Only the candidate can reschedule this interview.")
		return
	}
	c.Request.Body = nethttp.MaxBytesReader(c.Writer, c.Request.Body, 4<<10)
	var body struct {
		Slot database.InterviewSlot `json:"slot"`
	}
	if c.ShouldBindJSON(&body) != nil {
		writeError(c, 400, "invalid_interview_slot", "Choose a valid interview time.")
		return
	}
	result, err := h.repo.RescheduleWithGoogle(c.Request.Context(), id, candidate, body.Slot, func(connection database.GoogleConnection, eventID string, start, end time.Time) error {
		access, e := h.google.AccessToken(c.Request.Context(), connection.EncryptedRefreshToken)
		if e != nil {
			return e
		}
		busy, e := h.google.FreeBusy(c.Request.Context(), access, []string{"primary"}, start, end)
		if e != nil {
			return e
		}
		for _, periods := range busy {
			for _, period := range periods {
				if period.Start.Before(end) && period.End.After(start) {
					return ErrInterviewCalendarSlotBusy
				}
			}
		}
		return h.google.UpdateMeeting(c.Request.Context(), access, eventID, start, end)
	})
	if err != nil {
		if errors.Is(err, database.ErrInterviewConflict) {
			writeInterviewResult(c, nil, err)
		} else if errors.Is(err, database.ErrInterviewCalendarNotConnected) {
			writeError(c, 409, "calendar_connection_required", "Reconnect the Google Calendar that owns this event before rescheduling.")
		} else if errors.Is(err, ErrInterviewCalendarSlotBusy) {
			writeError(c, 409, "calendar_slot_unavailable", "The event organizer is busy at that time. Choose another offered slot.")
		} else {
			writeError(c, 503, "meeting_provider_unavailable", "Google Calendar could not update the interview. The booking remains unchanged.")
		}
		return
	}
	c.JSON(200, result)
}
func (h *InterviewHandler) myFeedback(c *gin.Context) {
	id, ok := assessmentID(c, "interviewId")
	if !ok {
		return
	}
	_, interviewer, _, ok := h.identity(c)
	if !ok {
		return
	}
	if interviewer == "" {
		writeError(c, 403, "forbidden", "Only an assigned interviewer can view this scorecard.")
		return
	}
	result, err := h.repo.MyFeedback(c.Request.Context(), id, interviewer)
	writeInterviewResult(c, result, err)
}
func (h *InterviewHandler) saveFeedback(submit bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := assessmentID(c, "interviewId")
		if !ok {
			return
		}
		_, interviewer, _, ok := h.identity(c)
		if !ok {
			return
		}
		if interviewer == "" {
			writeError(c, 403, "forbidden", "Only an assigned interviewer can save this scorecard.")
			return
		}
		c.Request.Body = nethttp.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
		var body struct {
			Notes          string         `json:"notes"`
			Recommendation string         `json:"recommendation"`
			Ratings        map[string]int `json:"ratings"`
		}
		if c.ShouldBindJSON(&body) != nil || len(body.Notes) > 5000 || len(body.Recommendation) > 5000 || body.Ratings == nil {
			writeError(c, 400, "invalid_scorecard", "Supply ratings and bounded notes.")
			return
		}
		if submit {
			rubric, err := h.repo.Rubric(c.Request.Context(), id, "", interviewer)
			if err != nil {
				writeInterviewResult(c, nil, err)
				return
			}
			var criteria []struct {
				ID          string `json:"id"`
				Description string `json:"description"`
			}
			if json.Unmarshal(rubric, &criteria) != nil || len(criteria) == 0 || strings.TrimSpace(body.Recommendation) == "" {
				writeError(c, 422, "incomplete_scorecard", "Complete each rubric rating and recommendation before submitting.")
				return
			}
			for _, criterion := range criteria {
				value, exists := body.Ratings[criterion.ID]
				if !exists || value < 1 || value > 5 {
					writeError(c, 422, "incomplete_scorecard", "Complete each rubric rating from 1 to 5.")
					return
				}
			}
		}
		result, err := h.repo.SaveFeedback(c.Request.Context(), id, interviewer, body.Notes, body.Recommendation, body.Ratings, submit)
		writeInterviewResult(c, result, err)
	}
}
func (h *InterviewHandler) waive(c *gin.Context) {
	id, ok := assessmentID(c, "interviewId")
	if !ok {
		return
	}
	reviewer, ok := assessmentID(c, "interviewerId")
	if !ok {
		return
	}
	identity, _ := authhttp.Identity(c)
	var body struct {
		Reason string `json:"reason"`
	}
	if c.ShouldBindJSON(&body) != nil || strings.TrimSpace(body.Reason) == "" || len(body.Reason) > 2000 {
		writeError(c, 400, "invalid_waiver", "A reason is required.")
		return
	}
	if err := h.repo.Waive(c.Request.Context(), id, identity.CompanyID, reviewer, strings.TrimSpace(body.Reason)); err != nil {
		writeInterviewResult(c, nil, err)
		return
	}
	c.Status(204)
}
func writeInterviewResult(c *gin.Context, result any, err error) {
	switch {
	case err == nil:
		c.JSON(200, result)
	case errors.Is(err, database.ErrInterviewNotFound):
		writeError(c, 404, "interview_not_found", "Interview not found.")
	case errors.Is(err, database.ErrInterviewConflict):
		writeError(c, 409, "interview_conflict", "Interview availability or scorecard changed.")
	case errors.Is(err, database.ErrInterviewAvailabilityInvalid):
		writeError(c, 422, "invalid_interview_availability", "Availability windows must be ordered, non-overlapping, and inside the interview stage dates.")
	default:
		writeAssessment(c, nil, err)
	}
}
