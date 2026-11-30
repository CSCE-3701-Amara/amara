package http

import (
	"errors"
	"net/http"

	"github.com/CSCE-3701-Amara/amara/internal/auth/application"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/gin-gonic/gin"
)

func RegisterInterviewerMFAEnrollmentRoutes(group *gin.RouterGroup, login *application.LoginService, mfa *application.MFAService) {
	group.POST("/auth/interviewer-mfa/enrollments", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		var input struct {
			Email     string `json:"email"`
			Password  string `json:"password"`
			EmailCode string `json:"emailCode"`
		}
		if !decodeProfileRequest(c.Writer, c.Request, &input) {
			return
		}
		enrollment, err := login.BeginInterviewerMFAEnrollment(c.Request.Context(), domain.Login{
			Email: input.Email, Password: input.Password, MFACode: input.EmailCode,
		})
		switch {
		case errors.Is(err, domain.ErrEmailMFARequired):
			c.Status(http.StatusAccepted)
		case errors.Is(err, domain.ErrInvalidCredentials), errors.Is(err, domain.ErrInvalidMFACode):
			writeProblem(c.Writer, http.StatusUnauthorized, "invalid_credentials", "Credentials or email code were invalid.")
		case errors.Is(err, domain.ErrAccountForbidden), errors.Is(err, domain.ErrAccountInactive):
			writeProblem(c.Writer, http.StatusForbidden, "enrollment_forbidden", "This account cannot enroll an interviewer authenticator.")
		case errors.Is(err, domain.ErrMFAAlreadyEnabled):
			writeProblem(c.Writer, http.StatusConflict, "mfa_already_enabled", "This interviewer already has an authenticator.")
		case errors.Is(err, domain.ErrLoginRateLimited):
			c.Header("Retry-After", "60")
			writeProblem(c.Writer, http.StatusTooManyRequests, "login_rate_limited", "Too many attempts.")
		case err != nil:
			writeProblem(c.Writer, http.StatusInternalServerError, "internal_error", "An internal server error occurred.")
		default:
			writeJSON(c.Writer, http.StatusOK, enrollment)
		}
	})
	group.POST("/auth/interviewer-mfa/enrollments/confirm", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		var input struct {
			EnrollmentToken string `json:"enrollmentToken"`
			Code            string `json:"code"`
		}
		if !decodeProfileRequest(c.Writer, c.Request, &input) {
			return
		}
		err := mfa.ConfirmInterviewerMFAEnrollment(c.Request.Context(), input.EnrollmentToken, input.Code)
		switch {
		case errors.Is(err, domain.ErrInvalidMFAEnrollmentProof), errors.Is(err, domain.ErrInvalidMFACode):
			writeProblem(c.Writer, http.StatusUnauthorized, "invalid_mfa_enrollment", "The enrollment proof or authenticator code is invalid.")
		case err != nil:
			writeProblem(c.Writer, http.StatusInternalServerError, "internal_error", "An internal server error occurred.")
		default:
			c.Status(http.StatusNoContent)
		}
	})
}
