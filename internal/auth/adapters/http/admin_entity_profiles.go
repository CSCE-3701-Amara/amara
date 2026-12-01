package http

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

// RegisterAdminRoutes mounts profile management on a system-admin router.
func (h *ProfileHandler) RegisterAdminRoutes(admin *gin.RouterGroup) {
	admin.GET("/candidates/:candidateId", profileForAccount("candidateId", h.getCandidate))
	admin.PATCH("/candidates/:candidateId", profileForAccount("candidateId", h.updateCandidateProfile))
	admin.GET("/companies/:companyId", profileForAccount("companyId", h.getCompany))
	admin.PATCH("/companies/:companyId", profileForAccount("companyId", h.updateCompanyProfile))
	admin.GET("/interviewers/:interviewerId", profileForAccount("interviewerId", h.getAdminInterviewer))
	admin.PATCH("/interviewers/:interviewerId", profileForAccount("interviewerId", h.updateAdminInterviewer))
}

func (h *ProfileHandler) getAdminInterviewer(c *gin.Context, id string) {
	profile, err := h.service.GetInterviewerForAdmin(c.Request.Context(), id)
	if err != nil {
		writeProfileError(c.Writer, err)
		return
	}
	writeJSON(c.Writer, http.StatusOK, makeInterviewerProfileResponse(profile))
}

func (h *ProfileHandler) updateAdminInterviewer(c *gin.Context, id string) {
	var input interviewerProfileRequest
	if !decodeProfileRequest(c.Writer, c.Request, &input) {
		return
	}
	profile, err := h.service.UpdateInterviewer(c.Request.Context(), id, input.Name)
	if err != nil {
		writeProfileError(c.Writer, err)
		return
	}
	writeJSON(c.Writer, http.StatusOK, makeInterviewerProfileResponse(profile))
}

func profileForAccount(param string, handle func(*gin.Context, string)) gin.HandlerFunc {
	return func(c *gin.Context) {
		var id pgtype.UUID
		if err := id.Scan(c.Param(param)); err != nil || !id.Valid {
			writeProblem(c.Writer, http.StatusBadRequest, "invalid_account_id", "The account ID must be a UUID.")
			return
		}
		handle(c, id.String())
	}
}
