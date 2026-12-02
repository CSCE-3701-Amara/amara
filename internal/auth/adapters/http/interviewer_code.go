package http

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/CSCE-3701-Amara/amara/internal/auth/application"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
)

type InterviewerCodeHandler struct {
	service  *application.InterviewerCodeService
	sessions ports.SessionValidator
}

func NewInterviewerCodeHandler(service *application.InterviewerCodeService, sessions ports.SessionValidator) *InterviewerCodeHandler {
	return &InterviewerCodeHandler{service: service, sessions: sessions}
}

func (h *InterviewerCodeHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.POST("/companies/me/interviewer-code", CompanyAuth(h.sessions, writeSessionError), h.generate)
}

func (h *InterviewerCodeHandler) generate(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	identity, _ := Identity(c)
	code, err := h.service.Generate(c.Request.Context(), identity.CompanyID)
	if err != nil {
		if errors.Is(err, domain.ErrCompanyNotFound) {
			writeProblem(c.Writer, http.StatusForbidden, "company_unavailable", "Only an active, approved company can create interviewer invitation codes.")
		} else {
			slog.ErrorContext(c.Request.Context(), "interviewer invitation code generation failed", "error", err)
			writeProblem(c.Writer, http.StatusInternalServerError, "internal_error", "The invitation code could not be created. Please try again.")
		}
		return
	}
	c.JSON(http.StatusCreated, gin.H{"code": code})
}
