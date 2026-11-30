package http

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// RegisterAdminRoutes mounts posting management on a system-admin router.
func (h *PostingHandler) RegisterAdminRoutes(admin *gin.RouterGroup) {
	route := admin.Group("/companies/:companyId/jobs")
	route.POST("", withPostingCompany(postingCompanyParam, h.create))
	route.GET("", withPostingCompany(postingCompanyParam, h.list))
	route.GET("/:id", withPostingCompany(postingCompanyParam, h.get))
	route.PUT("/:id", withPostingCompany(postingCompanyParam, h.update))
	route.DELETE("/:id", withPostingCompany(postingCompanyParam, h.deleteForCompany))
}

func withPostingCompany(resolve func(*gin.Context) (string, bool), handle func(*gin.Context, string)) gin.HandlerFunc {
	return func(c *gin.Context) {
		if companyID, ok := resolve(c); ok {
			handle(c, companyID)
		}
	}
}

func postingCompanyParam(c *gin.Context) (string, bool) {
	companyID := c.Param("companyId")
	if !validUUID(companyID) {
		writeError(c, http.StatusBadRequest, "invalid_company_id", "The company ID must be a UUID.")
		return "", false
	}
	return companyID, true
}

func (h *PostingHandler) deleteForCompany(c *gin.Context, companyID string) {
	if !validUUID(c.Param("id")) {
		writeError(c, http.StatusBadRequest, "invalid_posting_id", "The posting ID must be a UUID.")
		return
	}
	if err := h.service.Delete(c.Request.Context(), companyID, c.Param("id"), false); err != nil {
		writePostingError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
