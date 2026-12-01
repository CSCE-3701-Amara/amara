package http

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/CSCE-3701-Amara/amara/internal/auth/application"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/gin-gonic/gin"
)

type EntityReportHandler struct {
	service   *application.EntityReports
	validator ports.SessionValidator
}

func NewEntityReportHandler(service *application.EntityReports, validator ports.SessionValidator) (*EntityReportHandler, error) {
	if service == nil || validator == nil {
		return nil, errors.New("entity report dependencies must not be nil")
	}
	return &EntityReportHandler{service: service, validator: validator}, nil
}

func (h *EntityReportHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.POST("/entity-reports", AuthenticatedAuth(h.validator), h.create)
	admin := group.Group("/admin/entity-reports", SystemAdminAuth(h.validator))
	admin.GET("", h.list)
	admin.PATCH("/:reportId", h.resolve)
}

func (h *EntityReportHandler) create(c *gin.Context) {
	identity, ok := Identity(c)
	if !ok {
		authenticationRequired(c)
		return
	}
	var input struct {
		TargetType  string `json:"targetType"`
		TargetID    string `json:"targetId"`
		Reason      string `json:"reason"`
		EvidenceURL string `json:"evidenceUrl"`
	}
	if !decodeProfileRequest(c.Writer, c.Request, &input) {
		return
	}
	report, err := h.service.Create(c.Request.Context(), identity.AccountID, identity.AccountType, identity.CompanyID,
		domain.EntityReportCreate{TargetType: input.TargetType, TargetID: input.TargetID, Reason: input.Reason, EvidenceURL: input.EvidenceURL})
	if err != nil {
		writeEntityReportError(c, err)
		return
	}
	c.JSON(http.StatusCreated, report)
}

func (h *EntityReportHandler) list(c *gin.Context) {
	limit, err := strconv.ParseInt(c.DefaultQuery("limit", "20"), 10, 32)
	if err != nil || limit < 1 || limit > 100 {
		writeProblem(c.Writer, http.StatusBadRequest, "invalid_pagination", "Limit must be between 1 and 100.")
		return
	}
	offset, err := strconv.ParseInt(c.DefaultQuery("offset", "0"), 10, 64)
	if err != nil || offset < 0 {
		writeProblem(c.Writer, http.StatusBadRequest, "invalid_pagination", "Offset must be nonnegative.")
		return
	}
	page, err := h.service.List(c.Request.Context(), c.Query("status"), int32(limit), offset)
	if err != nil {
		writeEntityReportError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, page)
}

func (h *EntityReportHandler) resolve(c *gin.Context) {
	identity, ok := Identity(c)
	if !ok {
		authenticationRequired(c)
		return
	}
	var input struct {
		Status string `json:"status"`
		Notes  string `json:"notes"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || decoder.Decode(&struct{}{}) != io.EOF {
		writeProblem(c.Writer, http.StatusBadRequest, "invalid_json", "Request body must contain one valid report resolution.")
		return
	}
	report, err := h.service.Resolve(c.Request.Context(), c.Param("reportId"), identity.AccountID,
		domain.EntityReportResolution{Status: input.Status, Notes: input.Notes})
	if err != nil {
		writeEntityReportError(c, err)
		return
	}
	c.JSON(http.StatusOK, report)
}

func writeEntityReportError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidEntityReport):
		writeProblem(c.Writer, http.StatusUnprocessableEntity, "invalid_entity_report", "Report details or resolution are invalid.")
	case errors.Is(err, domain.ErrEntityReportTargetNotFound):
		writeProblem(c.Writer, http.StatusNotFound, "report_target_not_found", "The selected account is unavailable for reporting.")
	case errors.Is(err, domain.ErrEntityReportExists):
		writeProblem(c.Writer, http.StatusConflict, "duplicate_entity_report", "A report for this account is already being reviewed.")
	case errors.Is(err, domain.ErrEntityReportNotFound):
		writeProblem(c.Writer, http.StatusNotFound, "entity_report_not_found", "The report was not found.")
	case errors.Is(err, domain.ErrEntityReportReviewed):
		writeProblem(c.Writer, http.StatusConflict, "entity_report_closed", "The report is already closed.")
	default:
		writeProblem(c.Writer, http.StatusInternalServerError, "entity_reports_unavailable", "The report request could not be completed.")
	}
}
