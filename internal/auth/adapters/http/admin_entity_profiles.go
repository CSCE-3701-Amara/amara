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
