package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"

	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/CSCE-3701-Amara/amara/internal/cand/domain"
	httpserver "github.com/CSCE-3701-Amara/amara/internal/platform/http"
)

type ApplicationTrackingReader interface {
	List(ctx context.Context, candidateID string, filter domain.ApplicationFilter) (domain.ApplicationPage, error)
	Get(ctx context.Context, candidateID, applicationID string) (domain.ApplicationDetail, error)
	Withdraw(ctx context.Context, candidateID, applicationID, reason string) (domain.ApplicationDetail, error)
}

type ApplicationTrackingHandler struct {
	reader   ApplicationTrackingReader
	sessions ports.SessionValidator
}

func NewApplicationTrackingHandler(reader ApplicationTrackingReader, sessions ports.SessionValidator) *ApplicationTrackingHandler {
	return &ApplicationTrackingHandler{reader: reader, sessions: sessions}
}

func (h *ApplicationTrackingHandler) RegisterRoutes(group *gin.RouterGroup) {
	candidateAuth := authhttp.CandidateAuthWithErrorWriter(h.sessions, writeTrackingError)
	group.GET("/candidates/me/applications", candidateAuth, h.list)
	group.GET("/applications/:application_id", candidateAuth, h.get)
	group.POST("/applications/:application_id/withdrawal", candidateAuth, h.withdraw)
}

func (h *ApplicationTrackingHandler) list(c *gin.Context) {
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if err != nil || limit < 1 || limit > 100 {
		writeTrackingError(c, http.StatusBadRequest, "invalid_limit", "limit must be an integer between 1 and 100.")
		return
	}
	offset, err := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if err != nil || offset < 0 {
		writeTrackingError(c, http.StatusBadRequest, "invalid_offset", "offset must be a nonnegative integer.")
		return
	}
	filter := domain.ApplicationFilter{Limit: limit, Offset: offset, Status: c.Query("status")}
	identity, _ := authhttp.Identity(c)
	page, err := h.reader.List(c.Request.Context(), identity.AccountID, filter)
	if err != nil {
		writeTrackingError(c, http.StatusInternalServerError, "application_history_unavailable", "Application history could not be loaded.")
		return
	}
	c.JSON(http.StatusOK, page)
}

func (h *ApplicationTrackingHandler) get(c *gin.Context) {
	id := c.Param("application_id")
	var uuid pgtype.UUID
	if uuid.Scan(id) != nil || !strings.EqualFold(uuid.String(), id) {
		writeTrackingError(c, http.StatusBadRequest, "invalid_application_id", "id must be a UUID.")
		return
	}
	identity, _ := authhttp.Identity(c)
	detail, err := h.reader.Get(c.Request.Context(), identity.AccountID, id)
	switch {
	case errors.Is(err, domain.ErrApplicationNotFound):
		writeTrackingError(c, http.StatusNotFound, "application_not_found", "The application was not found.")
	case err != nil:
		writeTrackingError(c, http.StatusInternalServerError, "application_unavailable", "The application could not be loaded.")
	default:
		c.JSON(http.StatusOK, detail)
	}
}

func (h *ApplicationTrackingHandler) withdraw(c *gin.Context) {
	id := c.Param("application_id")
	var uuid pgtype.UUID
	if uuid.Scan(id) != nil || !strings.EqualFold(uuid.String(), id) {
		writeTrackingError(c, http.StatusBadRequest, "invalid_application_id", "id must be a UUID.")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	var request struct {
		Reason string `json:"reason"`
	}
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeTrackingError(c, http.StatusBadRequest, "invalid_withdrawal_request", "A nonempty reason is required.")
		return
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		writeTrackingError(c, http.StatusBadRequest, "invalid_withdrawal_request", "Provide exactly one JSON object.")
		return
	}
	request.Reason = strings.TrimSpace(request.Reason)
	if request.Reason == "" || len(request.Reason) > 2000 {
		writeTrackingError(c, http.StatusBadRequest, "invalid_withdrawal_request", "The reason must contain between 1 and 2000 characters.")
		return
	}
	identity, _ := authhttp.Identity(c)
	detail, err := h.reader.Withdraw(c.Request.Context(), identity.AccountID, id, request.Reason)
	switch {
	case errors.Is(err, domain.ErrApplicationNotFound):
		writeTrackingError(c, http.StatusNotFound, "application_not_found", "The application was not found.")
	case errors.Is(err, domain.ErrApplicationWithdrawalConflict):
		writeTrackingError(c, http.StatusConflict, "application_withdrawal_conflict", "This application can no longer be withdrawn.")
	case err != nil:
		writeTrackingError(c, http.StatusInternalServerError, "application_withdrawal_unavailable", "The application could not be withdrawn.")
	default:
		c.JSON(http.StatusOK, detail)
	}
}

func writeTrackingError(c *gin.Context, status int, code, message string) {
	httpserver.WriteProblem(c, httpserver.ProblemDetails{Status: status, Code: code, Detail: message})
}
