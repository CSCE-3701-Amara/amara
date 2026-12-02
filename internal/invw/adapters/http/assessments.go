package http

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	authdomain "github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	authports "github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
	"github.com/CSCE-3701-Amara/amara/internal/invw/ports"
)

type AssessmentHandler struct {
	runner         database.CodeRunner
	runs           chan struct{}
	repo           *database.AssessmentRepository
	sessions       authports.SessionValidator
	assistance     ports.AssistanceProvider
	consentVersion string
}

func NewAssessmentHandler(repo *database.AssessmentRepository, sessions authports.SessionValidator) *AssessmentHandler {
	return &AssessmentHandler{repo: repo, sessions: sessions}
}

func NewAssessmentHandlerWithAssistance(repo *database.AssessmentRepository, sessions authports.SessionValidator, assistance ports.AssistanceProvider, consentVersion string) *AssessmentHandler {
	return &AssessmentHandler{repo: repo, sessions: sessions, assistance: assistance, consentVersion: consentVersion}
}

func (h *AssessmentHandler) RegisterRoutes(v1 *gin.RouterGroup) {
	company := authhttp.CompanyAuth(h.sessions, writeError)
	v1.GET("/grading/submissions", authhttp.AuthenticatedAuth(h.sessions), h.pendingGrading)
	v1.GET("/grading/assessment-results/pending-decision", company, h.pendingAssessmentDecisions)
	v1.PUT("/assessment-attempts/:attemptId/reviewer-assignment", company, h.assignReviewer)
	v1.DELETE("/assessment-attempts/:attemptId/reviewer-assignment", company, h.unassignReviewer)
	v1.PUT("/assessment-attempts/:attemptId/questions/:questionId/reviewer-assignment", company, h.assignQuestionReviewer)
	v1.DELETE("/assessment-attempts/:attemptId/questions/:questionId/reviewer-assignment", company, h.unassignQuestionReviewer)
	v1.GET("/pipeline-executions/:executionId/rejection-feedback", company, h.rejectionFeedback)
	v1.PUT("/pipeline-executions/:executionId/rejection-feedback", company, h.rejectionFeedback)
	v1.POST("/pipeline-executions/:executionId/rejection-feedback/release", company, h.rejectionFeedback)
	v1.POST("/stage-executions/:stageExecutionId/decisions", company, h.stageDecision(false))
	v1.POST("/pipeline-stages/:stageId/decisions", company, h.stageDecision(true))
	v1.GET("/jobs/:id/pipeline/dashboard", company, h.pipelineDashboard)
	v1.POST("/pipeline-stages/:stageId/threshold/preview", company, h.stageThreshold(false))
	v1.PUT("/pipeline-stages/:stageId/threshold", company, h.stageThreshold(true))
	candidate := authhttp.CandidateAuthWithErrorWriter(h.sessions, writeError)
	v1.POST("/assessment-attempts/:attemptId/run", candidate, h.runCode)
	v1.PUT("/assessment-attempts/:attemptId/recordings/:questionId", candidate, h.saveRecording)
	v1.GET("/assessment-recordings/:recordingId", authhttp.AuthenticatedAuth(h.sessions), h.recording)
	v1.GET("/execution-languages", candidate, func(c *gin.Context) {
		names := []string{}
		if provider, ok := h.runner.(interface{ SupportedLanguages() []string }); ok {
			names = provider.SupportedLanguages()
		}
		c.JSON(200, names)
	})
	v1.GET("/assessment-instances", company, h.listCompanyInstances)
	v1.GET("/applications/:application_id/assessment-instances", authhttp.AuthenticatedAuth(h.sessions), h.listInstances)
	v1.POST("/assessment-attempts/:attemptId/extensions", company, h.extendAttemptDeadline)
	v1.POST("/assessment-instances/:instanceId/start", candidate, h.attempt("instanceId", true, false))
	v1.GET("/assessment-attempts/:attemptId", candidate, h.attempt("attemptId", false, false))
	v1.POST("/assessment-attempts/:attemptId/submission", candidate, h.attempt("attemptId", false, true))
	v1.PUT("/assessment-attempts/:attemptId/submissions/:questionId", candidate, h.save)
	v1.POST("/assessment-attempts/:attemptId/evaluation", authhttp.AuthenticatedAuth(h.sessions), h.evaluate)
	v1.GET("/assessment-attempts/:attemptId/evaluation", authhttp.CompanyAuth(h.sessions, writeError), h.review)
	v1.POST("/assessment-attempts/:attemptId/questions/:questionId/ai-review", authhttp.AuthenticatedAuth(h.sessions), h.queueAIReview)
	v1.GET("/assessment-attempts/:attemptId/ai-reviews", authhttp.AuthenticatedAuth(h.sessions), h.aiReviews)
	v1.GET("/assessment-attempts/:attemptId/ai-feedback-draft", authhttp.AuthenticatedAuth(h.sessions), h.aiFeedbackDraft)
	v1.PUT("/assessment-attempts/:attemptId/ai-feedback-draft", authhttp.AuthenticatedAuth(h.sessions), h.saveAIFeedbackDraft)
	v1.GET("/grading/ai-feedback-drafts", authhttp.CompanyAuth(h.sessions, writeError), h.pendingAIFeedbackDrafts)
	v1.GET("/grading/assessment-results/pending-release", authhttp.CompanyAuth(h.sessions, writeError), h.pendingAssessmentResultReleases)
	v1.GET("/assessment-assistance-capabilities", authhttp.AuthenticatedAuth(h.sessions), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"schemaVersion": "v1", "responseReview": h.assistance != nil, "candidateOptInRequired": true, "provider": "Google AI Studio / Gemini", "mode": "local_demo_paid_data_terms"})
	})
	v1.POST("/assessment-attempts/:attemptId/result-disclosure", authhttp.CompanyAuth(h.sessions, writeError), h.releaseResult)
	v1.POST("/interviews/:interviewId/outcome", authhttp.AuthenticatedAuth(h.sessions), h.interviewOutcome)
}

func (h *AssessmentHandler) listCompanyInstances(c *gin.Context) {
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
	application := strings.TrimSpace(c.Query("applicationId"))
	if application != "" {
		var id pgtype.UUID
		if id.Scan(application) != nil || !id.Valid {
			writeError(c, http.StatusBadRequest, "invalid_application_id", "Provide a valid application ID.")
			return
		}
	}
	identity, ok := authhttp.Identity(c)
	if !ok {
		writeError(c, http.StatusUnauthorized, "authentication_required", "Authentication is required.")
		return
	}
	page, err := h.repo.ListCompanyAssessmentInstances(c.Request.Context(), identity.AccountID, application, limit, offset)
	writeAssessment(c, page, err)
}

func (h *AssessmentHandler) pendingGrading(c *gin.Context) {
	identity, ok := authhttp.Identity(c)
	if !ok || identity.CompanyID == "" {
		writeError(c, http.StatusForbidden, "forbidden", "A company interviewer account is required.")
		return
	}
	reviewer := ""
	switch identity.AccountType {
	case authdomain.AccountTypeCompany:
	case authdomain.AccountTypeInterviewer:
		reviewer = identity.AccountID
	default:
		writeError(c, http.StatusForbidden, "forbidden", "A company interviewer account is required.")
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	page, err := h.repo.PendingHumanGrading(c.Request.Context(), identity.CompanyID, reviewer, limit, offset)
	writeAssessment(c, page, err)
}

func (h *AssessmentHandler) assignReviewer(c *gin.Context) {
	id, ok := assessmentID(c, "attemptId")
	if !ok {
		return
	}
	var body struct {
		ReviewerID string `json:"reviewerId" binding:"required"`
	}
	if c.ShouldBindJSON(&body) != nil {
		writeError(c, http.StatusBadRequest, "invalid_reviewer", "Choose an interviewer to assign this review.")
		return
	}
	var reviewer pgtype.UUID
	if reviewer.Scan(body.ReviewerID) != nil || !reviewer.Valid {
		writeError(c, http.StatusBadRequest, "invalid_reviewer", "Choose a valid interviewer.")
		return
	}
	identity, _ := authhttp.Identity(c)
	if err := h.repo.AssignHumanGrader(c.Request.Context(), identity.CompanyID, id, reviewer.String()); err != nil {
		writeAssessment(c, nil, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *AssessmentHandler) unassignReviewer(c *gin.Context) {
	id, ok := assessmentID(c, "attemptId")
	if !ok {
		return
	}
	identity, _ := authhttp.Identity(c)
	if err := h.repo.UnassignHumanGrader(c.Request.Context(), identity.CompanyID, id); err != nil {
		writeAssessment(c, nil, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *AssessmentHandler) assignQuestionReviewer(c *gin.Context) {
	attempt, ok := assessmentID(c, "attemptId")
	if !ok {
		return
	}
	question, ok := assessmentID(c, "questionId")
	if !ok {
		return
	}
	var body struct {
		ReviewerID      string `json:"reviewerId"`
		AssignToManager bool   `json:"assignToManager"`
	}
	if c.ShouldBindJSON(&body) != nil || (body.AssignToManager == (body.ReviewerID != "")) {
		writeError(c, http.StatusBadRequest, "invalid_reviewer", "Choose one stage-authorized interviewer or assign this answer to the hiring manager.")
		return
	}
	if !body.AssignToManager {
		var reviewer pgtype.UUID
		if reviewer.Scan(body.ReviewerID) != nil || !reviewer.Valid {
			writeError(c, http.StatusBadRequest, "invalid_reviewer", "Choose a valid interviewer.")
			return
		}
		body.ReviewerID = reviewer.String()
	}
	identity, _ := authhttp.Identity(c)
	if err := h.repo.AssignHumanQuestionGrader(c.Request.Context(), identity.CompanyID, attempt, question, body.ReviewerID); err != nil {
		writeAssessment(c, nil, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *AssessmentHandler) unassignQuestionReviewer(c *gin.Context) {
	attempt, ok := assessmentID(c, "attemptId")
	if !ok {
		return
	}
	question, ok := assessmentID(c, "questionId")
	if !ok {
		return
	}
	identity, _ := authhttp.Identity(c)
	if err := h.repo.UnassignHumanQuestionGrader(c.Request.Context(), identity.CompanyID, attempt, question); err != nil {
		writeAssessment(c, nil, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *AssessmentHandler) listInstances(c *gin.Context) {
	id, ok := assessmentID(c, "application_id")
	if !ok {
		return
	}
	identity, ok := authhttp.Identity(c)
	if !ok {
		writeError(c, http.StatusUnauthorized, "authentication_required", "Authentication is required.")
		return
	}
	var items json.RawMessage
	var err error
	switch identity.AccountType {
	case authdomain.AccountTypeCandidate:
		items, err = h.repo.ListInstances(c.Request.Context(), identity.AccountID, id)
	case authdomain.AccountTypeCompany:
		items, err = h.repo.ListInstancesForCompany(c.Request.Context(), identity.AccountID, id)
	default:
		writeError(c, http.StatusForbidden, "forbidden", "Only the candidate or hiring company can view these assessment instances.")
		return
	}
	writeAssessment(c, items, err)
}

func (h *AssessmentHandler) extendAttemptDeadline(c *gin.Context) {
	attempt, ok := assessmentID(c, "attemptId")
	if !ok {
		return
	}
	var body struct {
		AdditionalActiveSeconds int64   `json:"additionalActiveSeconds"`
		NewDeadline             *string `json:"newDeadline"`
		Reason                  string  `json:"reason" binding:"required"`
	}
	if c.ShouldBindJSON(&body) != nil || strings.TrimSpace(body.Reason) == "" || len(body.Reason) > 2000 || body.AdditionalActiveSeconds < 0 || body.AdditionalActiveSeconds == 0 && body.NewDeadline == nil {
		writeError(c, http.StatusBadRequest, "invalid_assessment_extension", "Provide additional active seconds or a new deadline, and a reason of at most 2,000 characters.")
		return
	}
	var deadline *time.Time
	if body.NewDeadline != nil {
		parsed, err := time.Parse(time.RFC3339, *body.NewDeadline)
		if err != nil {
			writeError(c, http.StatusBadRequest, "invalid_assessment_extension", "Provide the new deadline as an ISO 8601 date and time.")
			return
		}
		deadline = &parsed
	}
	identity, _ := authhttp.Identity(c)
	company := identity.AccountID
	result, err := h.repo.ExtendDeadline(c.Request.Context(), database.AssessmentDeadlineExtension{
		AttemptID: attempt, CompanyID: company, ActorID: identity.AccountID,
		AdditionalActiveSeconds: body.AdditionalActiveSeconds, NewDeadline: deadline, Reason: strings.TrimSpace(body.Reason),
	})
	writeAssessment(c, result, err)
}

func (h *AssessmentHandler) attempt(param string, start, submit bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := assessmentID(c, param)
		if !ok {
			return
		}
		identity, _ := authhttp.Identity(c)
		consentVersion := ""
		if start {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
			bodyBytes, err := io.ReadAll(c.Request.Body)
			if err != nil {
				writeError(c, http.StatusBadRequest, "invalid_assessment_start", "The assessment start request is invalid.")
				return
			}
			if len(bodyBytes) > 0 {
				var body struct {
					AIReviewConsent bool `json:"aiReviewConsent"`
				}
				if err := json.Unmarshal(bodyBytes, &body); err != nil {
					writeError(c, http.StatusBadRequest, "invalid_assessment_start", "The assessment start request is invalid.")
					return
				}
				if body.AIReviewConsent && h.assistance != nil {
					consentVersion = h.consentVersion
				}
			}
		}
		attempt, err := h.repo.CandidateAttemptWithConsent(c.Request.Context(), identity.AccountID, id, start, submit, consentVersion)
		writeAssessment(c, attempt, err)
	}
}

func (h *AssessmentHandler) save(c *gin.Context) {
	attempt, ok := assessmentID(c, "attemptId")
	if !ok {
		return
	}
	question, ok := assessmentID(c, "questionId")
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	var body struct {
		Response json.RawMessage `json:"response" binding:"required"`
	}
	if c.ShouldBindJSON(&body) != nil {
		writeError(c, http.StatusBadRequest, "invalid_answer", "A response is required.")
		return
	}
	if !h.languageSupported(body.Response) {
		writeError(c, http.StatusUnprocessableEntity, "unsupported_language", "Choose one of the supported programming languages.")
		return
	}
	identity, _ := authhttp.Identity(c)
	at, err := h.repo.SaveAnswer(c.Request.Context(), identity.AccountID, attempt, question, body.Response)
	writeAssessment(c, gin.H{"id": question, "attemptId": attempt, "questionId": question, "response": body.Response, "savedAt": at}, err)
}

// languageSupported rejects code answers the runner can never execute. Such an
// answer would otherwise be accepted now and fail grading on every retry.
func (h *AssessmentHandler) languageSupported(response json.RawMessage) bool {
	var code struct {
		Language *string `json:"language"`
	}
	if json.Unmarshal(response, &code) != nil || code.Language == nil {
		return true // not a code answer; format checks happen in the repository
	}
	provider, ok := h.runner.(interface{ SupportedLanguages() []string })
	if !ok {
		return true
	}
	return slices.Contains(provider.SupportedLanguages(), strings.ToLower(strings.TrimSpace(*code.Language)))
}

func (h *AssessmentHandler) evaluate(c *gin.Context) {
	id, ok := assessmentID(c, "attemptId")
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	var body struct {
		Evidence []database.QuestionEvidence `json:"evidence" binding:"required"`
	}
	if c.ShouldBindJSON(&body) != nil {
		writeError(c, http.StatusBadRequest, "invalid_evaluation", "Question evidence is required.")
		return
	}
	identity, _ := authhttp.Identity(c)
	if identity.CompanyID == "" {
		writeError(c, http.StatusForbidden, "forbidden", "A company interviewer account is required.")
		return
	}
	var err error
	switch identity.AccountType {
	case authdomain.AccountTypeCompany:
		err = h.repo.SaveQuestionReviewEvidence(c.Request.Context(), id, identity.CompanyID, "company", identity.CompanyID, body.Evidence)
	case authdomain.AccountTypeInterviewer:
		err = h.repo.FinalizeAssignedEvidence(c.Request.Context(), id, identity.CompanyID, identity.AccountID, body.Evidence)
		if err == database.ErrAssessmentConflict {
			err = h.repo.SaveAssignedMixedEvidence(c.Request.Context(), id, identity.CompanyID, identity.AccountID, body.Evidence)
		}
	default:
		writeError(c, http.StatusForbidden, "forbidden", "Only assigned interviewers can review assessment responses.")
		return
	}
	if err != nil {
		writeAssessment(c, nil, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *AssessmentHandler) review(c *gin.Context) {
	id, ok := assessmentID(c, "attemptId")
	if !ok {
		return
	}
	identity, _ := authhttp.Identity(c)
	result, err := h.repo.ReviewEvaluation(c.Request.Context(), id, identity.CompanyID)
	writeAssessment(c, result, err)
}

func (h *AssessmentHandler) releaseResult(c *gin.Context) {
	id, ok := assessmentID(c, "attemptId")
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	var body struct {
		Feedback    string `json:"feedback"`
		AIGenerated bool   `json:"aiGenerated"`
	}
	if c.ShouldBindJSON(&body) != nil || utf8.RuneCountInString(body.Feedback) > 5000 {
		writeError(c, http.StatusBadRequest, "invalid_assessment_feedback", "Candidate-facing feedback must not exceed 5,000 characters.")
		return
	}
	identity, _ := authhttp.Identity(c)
	if identity.CompanyID == "" || identity.AccountType != authdomain.AccountTypeCompany {
		writeError(c, http.StatusForbidden, "forbidden", "A company account is required.")
		return
	}
	err := h.repo.ReleaseAssessmentResult(c.Request.Context(), id, identity.CompanyID, strings.TrimSpace(body.Feedback), body.AIGenerated)
	if err != nil {
		writeAssessment(c, nil, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *AssessmentHandler) interviewOutcome(c *gin.Context) {
	id, ok := assessmentID(c, "interviewId")
	if !ok {
		return
	}
	identity, _ := authhttp.Identity(c)
	var company, interviewer string
	switch identity.AccountType {
	case authdomain.AccountTypeCompany:
		company = identity.CompanyID
	case authdomain.AccountTypeInterviewer:
		interviewer = identity.AccountID
	default:
		writeError(c, http.StatusForbidden, "forbidden", "Only interview staff can record the outcome.")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	var body struct {
		Outcome string `json:"outcome" binding:"required,oneof=held candidate_absent interviewer_absent"`
	}
	if c.ShouldBindJSON(&body) != nil {
		writeError(c, http.StatusBadRequest, "invalid_outcome", "An interview outcome is required.")
		return
	}
	result, err := h.repo.RecordInterviewOutcome(c.Request.Context(), id, company, interviewer, body.Outcome)
	writeAssessment(c, result, err)
}

func assessmentID(c *gin.Context, param string) (string, bool) {
	var id pgtype.UUID
	if id.Scan(c.Param(param)) != nil || !id.Valid {
		writeError(c, http.StatusBadRequest, "invalid_id", "The resource ID must be a UUID.")
		return "", false
	}
	return id.String(), true
}

func writeAssessment(c *gin.Context, result any, err error) {
	switch {
	case err == nil:
		c.JSON(http.StatusOK, result)
	case errors.Is(err, pgx.ErrNoRows):
		writeError(c, http.StatusNotFound, "assessment_not_found", "The requested resource was not found.")
	case errors.Is(err, database.ErrDecisionConflict):
		writeError(c, http.StatusConflict, "stage_decision_conflict", err.Error())
	case errors.Is(err, database.ErrThresholdConflict):
		writeError(c, http.StatusConflict, "stage_threshold_conflict", "The threshold or affected candidates changed. Refresh the dashboard and preview again.")
	case errors.Is(err, database.ErrAssessmentConflict):
		writeError(c, http.StatusConflict, "assessment_conflict", err.Error())
	case errors.Is(err, database.ErrAssessmentDeadlineConflict):
		writeError(c, http.StatusConflict, "assessment_deadline_conflict", "This assessment deadline has passed, is no longer active, or cannot be shortened.")
	case errors.Is(err, database.ErrAssessmentAIReviewNotReady), errors.Is(err, database.ErrAssessmentAIReviewConflict):
		writeError(c, http.StatusConflict, "ai_review_conflict", "This AI review is no longer available. Refresh and try again.")
	default:
		slog.ErrorContext(c.Request.Context(), "assessment request failed", "error", err)
		writeError(c, http.StatusInternalServerError, "internal_error", "The assessment request failed.")
	}
}
