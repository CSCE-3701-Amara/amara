package http

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
)

func (h *AssessmentHandler) rejectionFeedback(c *gin.Context) {
	id, ok := assessmentID(c, "executionId")
	if !ok {
		return
	}
	identity, _ := authhttp.Identity(c)
	if identity.CompanyID == "" {
		writeError(c, http.StatusForbidden, "forbidden", "A company account is required.")
		return
	}
	var draft *string
	if c.Request.Method == http.MethodPut {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32768)
		var body struct {
			Feedback string `json:"feedback" binding:"required,max=5000"`
		}
		if c.ShouldBindJSON(&body) != nil || strings.TrimSpace(body.Feedback) == "" {
			writeError(c, http.StatusBadRequest, "invalid_feedback", "Enter candidate feedback of up to 5,000 characters.")
			return
		}
		body.Feedback = strings.TrimSpace(body.Feedback)
		draft = &body.Feedback
	}
	result, err := h.repo.RejectionFeedback(c.Request.Context(), identity.CompanyID, id, draft, c.Request.Method == http.MethodPost)
	writeAssessment(c, result, err)
}
