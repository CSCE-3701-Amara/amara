package http

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
)

type sharedCandidateProfileResponse struct {
	Name              string `json:"name"`
	Biography         string `json:"biography,omitempty"`
	YearsOfExperience *int   `json:"yearsOfExperience,omitempty"`
	GithubProfile     string `json:"githubProfile,omitempty"`
	LinkedinProfile   string `json:"linkedinProfile,omitempty"`
	PortfolioLink     string `json:"portfolioLink,omitempty"`
}

func (h *ProfileHandler) createCandidateShare(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	identity, ok := Identity(c)
	if !ok {
		writeProblem(c.Writer, http.StatusInternalServerError, "internal_error", "An internal server error occurred.")
		return
	}
	token, err := h.service.CreateCandidateShare(c.Request.Context(), identity.AccountID)
	if errors.Is(err, domain.ErrAccountInactive) {
		writeProblem(c.Writer, http.StatusForbidden, "profile_inactive", "Only active candidate profiles can be shared.")
		return
	}
	if err != nil {
		writeProfileError(c.Writer, err)
		return
	}
	writeJSON(c.Writer, http.StatusOK, gin.H{"token": token})
}

func (h *ProfileHandler) getSharedCandidate(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("X-Robots-Tag", "noindex, nofollow")
	profile, err := h.service.GetSharedCandidate(c.Request.Context(), c.Param("token"))
	if err != nil {
		writeProfileError(c.Writer, err)
		return
	}
	writeJSON(c.Writer, http.StatusOK, sharedCandidateProfileResponse(profile))
}
