package http

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/CSCE-3701-Amara/amara/internal/cand/application"
	"github.com/CSCE-3701-Amara/amara/internal/cand/ports"
	httpserver "github.com/CSCE-3701-Amara/amara/internal/platform/http"
)

type JobInterestHandler struct {
	interests     *application.JobInterests
	feed          *application.JobFeed
	candidateAuth gin.HandlerFunc
}

func NewJobInterestHandler(interests *application.JobInterests, feed *application.JobFeed, candidateAuth gin.HandlerFunc) *JobInterestHandler {
	return &JobInterestHandler{interests: interests, feed: feed, candidateAuth: candidateAuth}
}

func (h *JobInterestHandler) RegisterRoutes(group *gin.RouterGroup) {
	auth := h.candidateAuth
	if auth == nil {
		auth = func(c *gin.Context) {
			c.Abort()
			writeInterestError(c, http.StatusUnauthorized, "authentication_required", "Candidate authentication is required.")
		}
	}
	group.GET("/candidate/job-interests", auth, h.forCandidate(h.listIDs))
	group.GET("/jobs/saved", auth, h.forCandidate(h.listFeed(ports.FeedSaved)))
	group.GET("/jobs/following", auth, h.forCandidate(h.listFeed(ports.FeedFollowing)))
	group.PUT("/candidate/saved-postings/:posting_id", auth, h.forCandidate(h.setInterest("posting_id", h.interests.SetSaved)))
	group.DELETE("/candidate/saved-postings/:posting_id", auth, h.forCandidate(h.setInterest("posting_id", h.interests.SetSaved)))
	group.PUT("/candidate/followed-companies/:company_id", auth, h.forCandidate(h.setInterest("company_id", h.interests.SetFollowed)))
	group.DELETE("/candidate/followed-companies/:company_id", auth, h.forCandidate(h.setInterest("company_id", h.interests.SetFollowed)))
}

func (h *JobInterestHandler) forCandidate(handler func(*gin.Context, string)) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		candidateID, ok := authenticatedCandidateID(c)
		if !ok {
			writeInterestError(c, http.StatusUnauthorized, "authentication_required", "Candidate authentication is required.")
			return
		}
		handler(c, candidateID)
	}
}

func (h *JobInterestHandler) listIDs(c *gin.Context, candidateID string) {
	ids, err := h.interests.ListIDs(c.Request.Context(), candidateID)
	if err != nil {
		writeInterestFailure(c, err)
		return
	}
	c.JSON(http.StatusOK, ids)
}

func (h *JobInterestHandler) listFeed(interest ports.FeedInterest) func(*gin.Context, string) {
	return func(c *gin.Context, candidateID string) {
		writeFeed(c, h.feed, candidateID, interest)
	}
}

func (h *JobInterestHandler) setInterest(param string, update func(context.Context, string, string, bool) error) func(*gin.Context, string) {
	return func(c *gin.Context, candidateID string) {
		err := update(c.Request.Context(), candidateID, c.Param(param), c.Request.Method == http.MethodPut)
		switch {
		case err == nil:
			c.Status(http.StatusNoContent)
		case errors.Is(err, application.ErrInvalidInterestTarget):
			writeInterestError(c, http.StatusBadRequest, "invalid_"+param, err.Error())
		case errors.Is(err, application.ErrInterestTargetMissing):
			writeInterestError(c, http.StatusNotFound, "interest_target_not_found", "The requested resource is unavailable.")
		default:
			writeInterestFailure(c, err)
		}
	}
}

func writeInterestFailure(c *gin.Context, err error) {
	slog.ErrorContext(c.Request.Context(), "candidate job interest request failed",
		"request_id", httpserver.RequestID(c.Request.Context()), "error", err)
	writeInterestError(c, http.StatusInternalServerError, "job_interests_unavailable", "The request could not be completed.")
}

func writeInterestError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"error": gin.H{"code": code, "message": message}})
}
