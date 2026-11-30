package http

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/CSCE-3701-Amara/amara/internal/job/application"
	"github.com/CSCE-3701-Amara/amara/internal/job/domain"
	httpserver "github.com/CSCE-3701-Amara/amara/internal/platform/http"
)

type TaxonomyHandler struct {
	service   *application.Taxonomies
	adminAuth gin.HandlerFunc
}

func NewTaxonomyHandler(service *application.Taxonomies, adminAuth gin.HandlerFunc) *TaxonomyHandler {
	return &TaxonomyHandler{service: service, adminAuth: adminAuth}
}

func (h *TaxonomyHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.GET("/job-posting-taxonomies/:kind", h.list(false))
	admin := group.Group("/admin/taxonomies/:kind", h.adminAuth)
	admin.GET("", h.list(true))
	admin.POST("", h.create)
	admin.PATCH("/:valueId", h.rename)
	admin.DELETE("/:valueId", h.retire)
}

func (h *TaxonomyHandler) list(includeRetired bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		values, err := h.service.List(c.Request.Context(), taxonomyKind(c), includeRetired)
		if err != nil {
			writeTaxonomyError(c, err)
			return
		}
		if values == nil {
			values = []domain.TaxonomyValue{}
		}
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{"values": values})
	}
}

func (h *TaxonomyHandler) create(c *gin.Context) {
	var input struct {
		Code  string `json:"code"`
		Label string `json:"label"`
	}
	if !decodeTaxonomyRequest(c, &input) {
		return
	}
	value, err := h.service.Create(c.Request.Context(), taxonomyKind(c), input.Code, input.Label)
	if err != nil {
		writeTaxonomyError(c, err)
		return
	}
	c.JSON(http.StatusCreated, value)
}

func (h *TaxonomyHandler) rename(c *gin.Context) {
	id, ok := taxonomyID(c)
	if !ok {
		return
	}
	var input struct {
		Label string `json:"label"`
	}
	if !decodeTaxonomyRequest(c, &input) {
		return
	}
	value, err := h.service.Rename(c.Request.Context(), taxonomyKind(c), id, input.Label)
	if err != nil {
		writeTaxonomyError(c, err)
		return
	}
	c.JSON(http.StatusOK, value)
}

func (h *TaxonomyHandler) retire(c *gin.Context) {
	id, ok := taxonomyID(c)
	if !ok {
		return
	}
	if err := h.service.Retire(c.Request.Context(), taxonomyKind(c), id); err != nil {
		writeTaxonomyError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func taxonomyKind(c *gin.Context) domain.TaxonomyKind {
	return domain.TaxonomyKind(c.Param("kind"))
}

func taxonomyID(c *gin.Context) (string, bool) {
	var id pgtype.UUID
	if err := id.Scan(c.Param("valueId")); err != nil || !id.Valid {
		httpserver.WriteProblem(c, httpserver.ProblemDetails{
			Status: http.StatusBadRequest, Code: "invalid_taxonomy_value_id", Detail: "The value ID must be a UUID.",
		})
		return "", false
	}
	return id.String(), true
}

func decodeTaxonomyRequest(c *gin.Context, input any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(input); err == nil {
		if err := decoder.Decode(&struct{}{}); errors.Is(err, io.EOF) {
			return true
		}
	}
	httpserver.WriteProblem(c, httpserver.ProblemDetails{
		Status: http.StatusBadRequest, Code: "invalid_json", Detail: "The request must contain one valid taxonomy JSON object.",
	})
	return false
}

func writeTaxonomyError(c *gin.Context, err error) {
	problem := httpserver.ProblemDetails{}
	switch {
	case errors.Is(err, domain.ErrTaxonomyNotFound):
		problem.Status, problem.Code, problem.Detail = http.StatusNotFound, "taxonomy_not_found", "The requested taxonomy was not found."
	case errors.Is(err, domain.ErrTaxonomyValueNotFound):
		problem.Status, problem.Code, problem.Detail = http.StatusNotFound, "taxonomy_value_not_found", "The requested taxonomy value was not found."
	case errors.Is(err, domain.ErrTaxonomyCodeInUse):
		problem.Status, problem.Code, problem.Detail = http.StatusConflict, "taxonomy_code_reserved", "The code is already reserved in this taxonomy."
	case errors.Is(err, domain.ErrInvalidTaxonomyValue):
		problem.Status, problem.Code, problem.Detail = http.StatusUnprocessableEntity, "invalid_taxonomy_value", err.Error()
	default:
		slog.ErrorContext(c.Request.Context(), "job posting taxonomy request failed", "request_id", httpserver.RequestID(c.Request.Context()), "error", err)
		problem.Status, problem.Code, problem.Detail = http.StatusInternalServerError, "taxonomy_unavailable", "The taxonomy request could not be completed."
	}
	httpserver.WriteProblem(c, problem)
}
