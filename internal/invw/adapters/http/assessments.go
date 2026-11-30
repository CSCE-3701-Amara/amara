package http

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	authdomain "github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	authports "github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
)

type AssessmentHandler struct {
	runner   database.CodeRunner
	runs     chan struct{}
	repo     *database.AssessmentRepository
	sessions authports.SessionValidator
}

func NewAssessmentHandler(repo *database.AssessmentRepository, sessions authports.SessionValidator) *AssessmentHandler {
	return &AssessmentHandler{repo: repo, sessions: sessions}
}

func (h *AssessmentHandler) RegisterRoutes(v1 *gin.RouterGroup) {
	company := authhttp.CompanyAuth(h.sessions, writeError)
	v1.GET("/grading/submissions", authhttp.AuthenticatedAuth(h.sessions), h.pendingGrading)
	v1.PUT("/assessment-attempts/:attemptId/reviewer-assignment", company, h.assignReviewer)
	v1.DELETE("/assessment-attempts/:attemptId/reviewer-assignment", company, h.unassignReviewer)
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
	v1.GET("/applications/:application_id/assessment-instances", candidate, h.listInstances)
	v1.POST("/assessment-instances/:instanceId/start", candidate, h.attempt("instanceId", true, false))
	v1.GET("/assessment-attempts/:attemptId", candidate, h.attempt("attemptId", false, false))
	v1.POST("/assessment-attempts/:attemptId/submission", candidate, h.attempt("attemptId", false, true))
	v1.PUT("/assessment-attempts/:attemptId/submissions/:questionId", candidate, h.save)
	v1.POST("/assessment-attempts/:attemptId/evaluation", authhttp.AuthenticatedAuth(h.sessions), h.evaluate)
	v1.GET("/assessment-attempts/:attemptId/evaluation", authhttp.CompanyAuth(h.sessions, writeError), h.review)
	v1.POST("/assessment-attempts/:attemptId/result-disclosure", authhttp.CompanyAuth(h.sessions, writeError), h.releaseResult)
	v1.POST("/interviews/:interviewId/outcome", authhttp.AuthenticatedAuth(h.sessions), h.interviewOutcome)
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

func (h *AssessmentHandler) listInstances(c *gin.Context) {
	id, ok := assessmentID(c, "application_id")
	if !ok {
		return
	}
	identity, _ := authhttp.Identity(c)
	items, err := h.repo.ListInstances(c.Request.Context(), identity.AccountID, id)
	writeAssessment(c, items, err)
}

func (h *AssessmentHandler) attempt(param string, start, submit bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := assessmentID(c, param)
		if !ok {
			return
		}
		identity, _ := authhttp.Identity(c)
		attempt, err := h.repo.CandidateAttempt(c.Request.Context(), identity.AccountID, id, start, submit)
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
		err = h.repo.FinalizeEvidence(c.Request.Context(), id, identity.CompanyID, body.Evidence)
		if err == database.ErrAssessmentConflict {
			err = h.repo.SaveMixedEvidence(c.Request.Context(), id, identity.CompanyID, body.Evidence)
		}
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
		Feedback    string `json:"feedback" binding:"required"`
		AIGenerated bool   `json:"aiGenerated"`
	}
	if c.ShouldBindJSON(&body) != nil || strings.TrimSpace(body.Feedback) == "" {
		writeError(c, http.StatusBadRequest, "invalid_assessment_feedback", "Candidate-facing feedback is required.")
		return
	}
	identity, _ := authhttp.Identity(c)
	if identity.CompanyID == "" {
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
	default:
		slog.ErrorContext(c.Request.Context(), "assessment request failed", "error", err)
		writeError(c, http.StatusInternalServerError, "internal_error", "The assessment request failed.")
	}
}
