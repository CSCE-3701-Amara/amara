package http

import (
	"context"
	"errors"
	"net/http"

	"github.com/CSCE-3701-Amara/amara/internal/auth/application"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/gin-gonic/gin"
)

type mfaEnrollmentEmailRepository interface {
	MFAEnrollmentEmail(context.Context, string, domain.AccountType) (string, error)
}

type MFAEnrollmentHandler struct {
	service   *application.MFAService
	validator ports.SessionValidator
	emails    mfaEnrollmentEmailRepository
}

func NewMFAEnrollmentHandler(service *application.MFAService, validator ports.SessionValidator, emails mfaEnrollmentEmailRepository) (*MFAEnrollmentHandler, error) {
	if service == nil || validator == nil || emails == nil {
		return nil, errors.New("MFA enrollment dependencies must not be nil")
	}
	return &MFAEnrollmentHandler{service: service, validator: validator, emails: emails}, nil
}

func (h *MFAEnrollmentHandler) RegisterRoutes(group *gin.RouterGroup) {
	routes := group.Group("/auth/mfa", AuthenticatedAuth(h.validator))
	routes.GET("", h.status)
	routes.POST("/enrollments", h.begin)
	routes.POST("/enrollments/confirm", h.confirm)
}

func (h *MFAEnrollmentHandler) status(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	identity, ok := Identity(c)
	if !ok {
		writeProblem(c.Writer, http.StatusInternalServerError, "internal_error", "An internal server error occurred.")
		return
	}
	if identity.AccountType != domain.AccountTypeCandidate && identity.AccountType != domain.AccountTypeInterviewer && identity.AccountType != domain.AccountTypeCompany {
		writeProblem(c.Writer, http.StatusForbidden, "mfa_enrollment_forbidden", "This account cannot manage an authenticator.")
		return
	}
	record, err := h.service.Status(c.Request.Context(), identity.AccountID, identity.AccountType)
	if err != nil {
		writeProblem(c.Writer, http.StatusInternalServerError, "mfa_status_unavailable", "Authenticator status is temporarily unavailable.")
		return
	}
	writeJSON(c.Writer, http.StatusOK, gin.H{"enabled": record})
}

func (h *MFAEnrollmentHandler) begin(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	identity, ok := Identity(c)
	if !ok {
		writeProblem(c.Writer, http.StatusInternalServerError, "internal_error", "An internal server error occurred.")
		return
	}
	if identity.AccountType != domain.AccountTypeCandidate && identity.AccountType != domain.AccountTypeInterviewer && identity.AccountType != domain.AccountTypeCompany {
		writeProblem(c.Writer, http.StatusForbidden, "mfa_enrollment_forbidden", "This account cannot enroll an authenticator.")
		return
	}
	email, err := h.emails.MFAEnrollmentEmail(c.Request.Context(), identity.AccountID, identity.AccountType)
	if err != nil {
		writeProfileError(c.Writer, err)
		return
	}
	enrollment, err := h.service.BeginEnrollment(c.Request.Context(), identity.AccountID, identity.AccountType, email)
	switch {
	case errors.Is(err, domain.ErrMFAAlreadyEnabled):
		writeProblem(c.Writer, http.StatusConflict, "mfa_already_enabled", "An authenticator is already enabled for this account.")
	case err != nil:
		writeProblem(c.Writer, http.StatusInternalServerError, "mfa_enrollment_unavailable", "Authenticator enrollment is temporarily unavailable.")
	default:
		writeJSON(c.Writer, http.StatusOK, gin.H{"provisioningUri": enrollment.ProvisioningURI})
	}
}

func (h *MFAEnrollmentHandler) confirm(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	identity, ok := Identity(c)
	if !ok {
		writeProblem(c.Writer, http.StatusInternalServerError, "internal_error", "An internal server error occurred.")
		return
	}
	if identity.AccountType != domain.AccountTypeCandidate && identity.AccountType != domain.AccountTypeInterviewer && identity.AccountType != domain.AccountTypeCompany {
		writeProblem(c.Writer, http.StatusForbidden, "mfa_enrollment_forbidden", "This account cannot confirm an authenticator.")
		return
	}
	var input struct {
		Code string `json:"code"`
	}
	if !decodeProfileRequest(c.Writer, c.Request, &input) {
		return
	}
	if err := h.service.ConfirmEnrollment(c.Request.Context(), identity.AccountID, identity.AccountType, input.Code); err != nil {
		if errors.Is(err, domain.ErrInvalidMFACode) {
			writeProblem(c.Writer, http.StatusUnprocessableEntity, "invalid_mfa_code", "Enter the current six-digit code from your authenticator.")
			return
		}
		writeProblem(c.Writer, http.StatusInternalServerError, "mfa_enrollment_unavailable", "Authenticator enrollment is temporarily unavailable.")
		return
	}
	c.Status(http.StatusNoContent)
}
