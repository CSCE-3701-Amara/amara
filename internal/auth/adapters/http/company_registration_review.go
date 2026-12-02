package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
)

type CompanyRegistrationReviewRepository interface {
	ListCompanyRegistrationReviews(context.Context, string, int32, int64) (domain.CompanyRegistrationPage, error)
	GetCompanyRegistrationReview(context.Context, string) (domain.CompanyRegistrationReview, error)
	ReviewCompanyRegistration(context.Context, string, string, domain.CompanyRegistrationDecision) (domain.CompanyRegistrationReview, error)
}

type CompanyRegistrationReviewHandler struct {
	repository CompanyRegistrationReviewRepository
	validator  ports.SessionValidator
}

func NewCompanyRegistrationReviewHandler(repository CompanyRegistrationReviewRepository, validator ports.SessionValidator) *CompanyRegistrationReviewHandler {
	return &CompanyRegistrationReviewHandler{repository: repository, validator: validator}
}

func (h *CompanyRegistrationReviewHandler) RegisterRoutes(group *gin.RouterGroup) {
	reviews := group.Group("/admin/company-registration-requests", SystemAdminAuth(h.validator))
	reviews.GET("", h.list)
	reviews.GET("/:requestId", h.get)
	reviews.POST("/:requestId/review", h.review)
}

func (h *CompanyRegistrationReviewHandler) list(c *gin.Context) {
	status := c.DefaultQuery("status", domain.PendingReview)
	switch status {
	case domain.PendingReview, domain.CompanyRegistrationApproved, domain.CompanyRegistrationRejected:
	default:
		writeProblem(c.Writer, http.StatusBadRequest, "invalid_status", "Unknown registration status.")
		return
	}
	limit, err := strconv.ParseInt(c.DefaultQuery("limit", "20"), 10, 32)
	if err != nil || limit < 1 || limit > 100 {
		writeProblem(c.Writer, http.StatusBadRequest, "invalid_limit", "Limit must be between 1 and 100.")
		return
	}
	offset, err := strconv.ParseInt(c.DefaultQuery("offset", "0"), 10, 64)
	if err != nil || offset < 0 {
		writeProblem(c.Writer, http.StatusBadRequest, "invalid_offset", "Offset must be a nonnegative integer.")
		return
	}
	page, err := h.repository.ListCompanyRegistrationReviews(c.Request.Context(), status, int32(limit), offset)
	if err != nil {
		writeCompanyReviewError(c, err)
		return
	}
	c.JSON(http.StatusOK, page)
}

func (h *CompanyRegistrationReviewHandler) get(c *gin.Context) {
	review, err := h.repository.GetCompanyRegistrationReview(c.Request.Context(), c.Param("requestId"))
	if err != nil {
		writeCompanyReviewError(c, err)
		return
	}
	c.JSON(http.StatusOK, review)
}

func (h *CompanyRegistrationReviewHandler) review(c *gin.Context) {
	identity, ok := Identity(c)
	if !ok {
		authenticationRequired(c)
		return
	}
	var decision *domain.CompanyRegistrationDecision
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decision); err != nil || decision == nil || decoder.Decode(&struct{}{}) != io.EOF {
		writeProblem(c.Writer, http.StatusBadRequest, "invalid_json", "Request body must contain one valid review decision.")
		return
	}
	normalized := decision.Normalized()
	if err := normalized.Validate(); err != nil {
		writeCompanyReviewError(c, err)
		return
	}
	review, err := h.repository.ReviewCompanyRegistration(c.Request.Context(), c.Param("requestId"), identity.AccountID, normalized)
	if err != nil {
		writeCompanyReviewError(c, err)
		return
	}
	c.JSON(http.StatusOK, review)
}

func writeCompanyReviewError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidCompanyRegistrationRequestID):
		writeProblem(c.Writer, http.StatusBadRequest, "invalid_request_id", "Request ID must be a UUID.")
	case errors.Is(err, domain.ErrCompanyRegistrationNotFound):
		writeProblem(c.Writer, http.StatusNotFound, "company_registration_not_found", "Company registration request was not found.")
	case errors.Is(err, domain.ErrCompanyRegistrationExists):
		writeProblem(c.Writer, http.StatusConflict, "company_registration_exists", "The company account conflicts with an existing account.")
	case errors.Is(err, domain.ErrCompanyRegistrationReviewed):
		writeProblem(c.Writer, http.StatusConflict, "company_registration_reviewed", "Company registration request already has a final decision.")
	case errors.Is(err, domain.ErrInvalidCompanyReview):
		writeProblem(c.Writer, http.StatusUnprocessableEntity, "invalid_review", "Confirm the requester’s identity to approve. Rejection and information requests require a reason. Review text must stay within the allowed lengths.")
	default:
		slog.ErrorContext(c.Request.Context(), "company registration review failed", "error", err)
		writeProblem(c.Writer, http.StatusInternalServerError, "company_registration_review_unavailable", "Company registration review is temporarily unavailable.")
	}
}
