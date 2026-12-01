package http

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/CSCE-3701-Amara/amara/internal/auth/application"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/gin-gonic/gin"
)

func RegisterManagedCredentialRoutes(group *gin.RouterGroup, validator ports.SessionValidator, service *application.ManagedCredentialService) {
	group.PUT("/auth/password", AuthenticatedAuth(validator), func(c *gin.Context) {
		identity, ok := Identity(c)
		if !ok {
			writeProblem(c.Writer, http.StatusUnauthorized, "authentication_required", "Authentication is required.")
			return
		}
		var input struct {
			CurrentPassword string `json:"currentPassword"`
			NewPassword     string `json:"newPassword"`
		}
		if !decodeProfileRequest(c.Writer, c.Request, &input) {
			return
		}
		err := service.ChangePassword(c.Request.Context(), identity.AccountType, identity.AccountID, input.CurrentPassword, input.NewPassword)
		switch {
		case errors.Is(err, domain.ErrInvalidSession):
			writeProblem(c.Writer, http.StatusUnauthorized, "authentication_required", "Authentication is required.")
		case errors.Is(err, domain.ErrCurrentPassword):
			writeProblem(c.Writer, http.StatusUnprocessableEntity, "current_password_invalid", "The current password is incorrect.")
		case errors.Is(err, domain.ErrInvalidRegistration):
			writeProblem(c.Writer, http.StatusUnprocessableEntity, "invalid_password", err.Error())
		case err != nil:
			writeProblem(c.Writer, http.StatusInternalServerError, "internal_error", "The password could not be changed.")
		default:
			c.Status(http.StatusNoContent)
		}
	})

	group.POST("/auth/password-reset-requests", func(c *gin.Context) {
		var input struct {
			Email string `json:"email"`
		}
		if !decodeProfileRequest(c.Writer, c.Request, &input) {
			return
		}
		err := service.RequestPasswordReset(c.Request.Context(), input.Email)
		if errors.Is(err, domain.ErrCredentialDelivery) {
			slog.WarnContext(c.Request.Context(), "password reset email delivery failed", "error", err)
		} else if err != nil {
			slog.ErrorContext(c.Request.Context(), "password reset request failed", "error", err)
			writeProblem(c.Writer, http.StatusInternalServerError, "internal_error", "An internal server error occurred.")
			return
		}
		writeJSON(c.Writer, http.StatusAccepted, gin.H{
			"message": "If an account exists for that email, password reset instructions will be sent.",
		})
	})

	group.POST("/admin/accounts", SystemAdminAuth(validator), func(c *gin.Context) {
		identity, ok := Identity(c)
		cookie, err := c.Request.Cookie(sessionCookieName)
		if !ok || err != nil {
			writeProblem(c.Writer, http.StatusUnauthorized, "authentication_required", "Authentication is required.")
			return
		}
		var input domain.ManagedAccountCreate
		if !decodeProfileRequest(c.Writer, c.Request, &input) {
			return
		}
		account, err := service.Create(c.Request.Context(), identity.AccountID, cookie.Value, input)
		switch {
		case errors.Is(err, domain.ErrInvalidSession):
			writeProblem(c.Writer, http.StatusUnauthorized, "authentication_required", "Authentication is required.")
		case errors.Is(err, domain.ErrEmailAlreadyExists):
			writeProblem(c.Writer, http.StatusConflict, "email_already_exists", "An account already uses this email address.")
		case errors.Is(err, domain.ErrCompanyNotFound):
			writeProblem(c.Writer, http.StatusUnprocessableEntity, "invalid_company", "The interviewer requires an eligible company association.")
		case errors.Is(err, domain.ErrInvalidRegistration):
			writeProblem(c.Writer, http.StatusUnprocessableEntity, "invalid_account", err.Error())
		case errors.Is(err, domain.ErrCredentialDelivery):
			writeProblem(c.Writer, http.StatusServiceUnavailable, "credential_delivery_failed", "The activation code could not be sent.")
		case err != nil:
			writeProblem(c.Writer, http.StatusInternalServerError, "internal_error", "An internal server error occurred.")
		default:
			writeJSON(c.Writer, http.StatusCreated, account)
		}
	})

	group.POST("/auth/credential-verifications", func(c *gin.Context) {
		var input struct {
			Code        string `json:"code"`
			NewPassword string `json:"newPassword"`
		}
		if !decodeProfileRequest(c.Writer, c.Request, &input) {
			return
		}
		err := service.Complete(c.Request.Context(), input.Code, input.NewPassword)
		switch {
		case errors.Is(err, domain.ErrInvalidCredentialCode):
			writeProblem(c.Writer, http.StatusUnprocessableEntity, "invalid_credential_code", "The credential code is invalid or expired.")
		case errors.Is(err, domain.ErrInvalidRegistration):
			writeProblem(c.Writer, http.StatusUnprocessableEntity, "invalid_password", err.Error())
		case err != nil:
			writeProblem(c.Writer, http.StatusInternalServerError, "internal_error", "An internal server error occurred.")
		default:
			c.Status(http.StatusNoContent)
		}
	})
}
