package http

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	authdomain "github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
	"github.com/gin-gonic/gin"
)

func (h *AssessmentHandler) queueAIReview(c *gin.Context) {
	if h.assistance == nil {
		writeError(c, http.StatusServiceUnavailable, "ai_assistance_unavailable", "AI response review is disabled. Human review remains available.")
		return
	}
	attempt, ok := assessmentID(c, "attemptId")
	if !ok {
		return
	}
	question, ok := assessmentID(c, "questionId")
	if !ok {
		return
	}
	company, reviewer, ok := assessmentReviewActor(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "Only the hiring company or the assigned interviewer can request an AI review.")
		return
	}
	job, err := h.repo.QueueAssessmentAIReview(c.Request.Context(), attempt, question, company, reviewer)
	if err != nil {
		writeAIReviewError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, job)
}

func (h *AssessmentHandler) aiReviews(c *gin.Context) {
	attempt, ok := assessmentID(c, "attemptId")
	if !ok {
		return
	}
	company, reviewer, ok := assessmentReviewActor(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "Only the hiring company or the assigned interviewer can view AI review observations.")
		return
	}
	items, err := h.repo.AssessmentAIReviewsForAttempt(c.Request.Context(), attempt, company, reviewer)
	if err != nil {
		writeAssessment(c, nil, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": items})
}

func (h *AssessmentHandler) aiFeedbackDraft(c *gin.Context) {
	attempt, ok := assessmentID(c, "attemptId")
	if !ok {
		return
	}
	company, reviewer, ok := assessmentReviewActor(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "Only the hiring company or the assigned interviewer can view the AI feedback draft.")
		return
	}
	draft, err := h.repo.AssessmentAIFeedbackDraft(c.Request.Context(), attempt, company, reviewer)
	writeAssessment(c, draft, err)
}

func (h *AssessmentHandler) saveAIFeedbackDraft(c *gin.Context) {
	attempt, ok := assessmentID(c, "attemptId")
	if !ok {
		return
	}
	company, reviewer, ok := assessmentReviewActor(c)
	if !ok {
		writeError(c, http.StatusForbidden, "forbidden", "Only the hiring company or the assigned interviewer can edit the AI feedback draft.")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	var body struct {
		Draft string `json:"draft"`
	}
	if c.ShouldBindJSON(&body) != nil || strings.TrimSpace(body.Draft) == "" || utf8.RuneCountInString(body.Draft) > 5000 {
		writeError(c, http.StatusBadRequest, "invalid_ai_feedback_draft", "Candidate feedback must contain 1 to 5,000 characters.")
		return
	}
	if err := h.repo.SaveAssessmentAIFeedbackDraft(c.Request.Context(), attempt, company, reviewer, strings.TrimSpace(body.Draft)); err != nil {
		writeAIReviewError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *AssessmentHandler) pendingAIFeedbackDrafts(c *gin.Context) {
	identity, _ := authhttp.Identity(c)
	if identity.AccountType != authdomain.AccountTypeCompany || identity.CompanyID == "" {
		writeError(c, http.StatusForbidden, "forbidden", "Only a company account can approve and release candidate feedback.")
		return
	}
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if err != nil || limit < 1 || limit > 100 {
		writeError(c, http.StatusBadRequest, "invalid_pagination", "Limit must be between 1 and 100.")
		return
	}
	offset, err := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if err != nil || offset < 0 {
		writeError(c, http.StatusBadRequest, "invalid_pagination", "Offset must be a non-negative integer.")
		return
	}
	items, err := h.repo.PendingAssessmentAIFeedbackDrafts(c.Request.Context(), identity.CompanyID, limit, offset)
	writeAssessment(c, gin.H{"data": items, "pagination": gin.H{"limit": limit, "offset": offset}}, err)
}

func (h *AssessmentHandler) pendingAssessmentDecisions(c *gin.Context) {
	identity, _ := authhttp.Identity(c)
	if identity.CompanyID == "" {
		writeError(c, http.StatusForbidden, "forbidden", "Only a company account can review assessment decisions.")
		return
	}
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if err != nil || limit < 1 || limit > 100 {
		writeError(c, http.StatusBadRequest, "invalid_pagination", "Limit must be between 1 and 100.")
		return
	}
	offset, err := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if err != nil || offset < 0 {
		writeError(c, http.StatusBadRequest, "invalid_pagination", "Offset must be a non-negative integer.")
		return
	}
	result, err := h.repo.PendingAssessmentDecisions(c.Request.Context(), identity.CompanyID, limit, offset)
	writeAssessment(c, result, err)
}

func (h *AssessmentHandler) pendingAssessmentResultReleases(c *gin.Context) {
	identity, _ := authhttp.Identity(c)
	if identity.AccountType != authdomain.AccountTypeCompany || identity.CompanyID == "" {
		writeError(c, http.StatusForbidden, "forbidden", "Only a company account can release candidate assessment results.")
		return
	}
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if err != nil || limit < 1 || limit > 100 {
		writeError(c, http.StatusBadRequest, "invalid_pagination", "Limit must be between 1 and 100.")
		return
	}
	offset, err := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if err != nil || offset < 0 {
		writeError(c, http.StatusBadRequest, "invalid_pagination", "Offset must be a non-negative integer.")
		return
	}
	items, err := h.repo.PendingAssessmentResultReleases(c.Request.Context(), identity.CompanyID, limit, offset)
	writeAssessment(c, gin.H{"data": items, "pagination": gin.H{"limit": limit, "offset": offset}}, err)
}

func assessmentReviewActor(c *gin.Context) (company, reviewer string, ok bool) {
	identity, found := authhttp.Identity(c)
	if !found || identity.CompanyID == "" {
		return "", "", false
	}
	switch identity.AccountType {
	case authdomain.AccountTypeCompany:
		return identity.CompanyID, "", true
	case authdomain.AccountTypeInterviewer:
		return identity.CompanyID, identity.AccountID, true
	default:
		return "", "", false
	}
}

func writeAIReviewError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, database.ErrAssessmentAIConsentRequired):
		writeError(c, http.StatusPreconditionFailed, "candidate_ai_consent_required", "The candidate did not opt in to sharing assessment answers for AI review.")
	case errors.Is(err, database.ErrAssessmentAIReviewNotReady):
		writeError(c, http.StatusConflict, "assessment_response_not_eligible", "This response is not eligible for AI review. The attempt must be submitted and the stage must remain available for review.")
	case errors.Is(err, database.ErrAssessmentAIReviewConflict):
		writeError(c, http.StatusConflict, "ai_review_conflict", "This AI review or feedback draft is no longer available. Refresh and try again.")
	default:
		writeAssessment(c, nil, err)
	}
}
