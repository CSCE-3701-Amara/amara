package http

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
)

func (h *OfferHandler) rejectFinalist(c *gin.Context) {
	viewer, ok := offerViewer(c)
	if !ok {
		return
	}
	applicationID, ok := offerResourceID(c, "application_id")
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	var request struct {
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_finalist_rejection", "A rejection request is required.")
		return
	}
	reason := strings.TrimSpace(request.Reason)
	if reason == "" {
		writeError(c, http.StatusUnprocessableEntity, "invalid_finalist_rejection", "A rejection reason is required.")
		return
	}
	items, err := h.repo.RejectFinalists(c.Request.Context(), viewer.CompanyID, "", []string{applicationID}, reason)
	if err != nil {
		writeFinalistRejectionResult(c, nil, err)
		return
	}
	writeFinalistRejectionResult(c, items[0], nil)
}

func (h *OfferHandler) rejectJobFinalists(c *gin.Context) {
	viewer, ok := offerViewer(c)
	if !ok {
		return
	}
	postingID, ok := offerResourceID(c, "id")
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	var request struct {
		ApplicationIDs []string `json:"applicationIds"`
		Reason         string   `json:"reason"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_finalist_rejection", "A rejection request is required.")
		return
	}
	reason := strings.TrimSpace(request.Reason)
	if reason == "" || len(request.ApplicationIDs) < 1 || len(request.ApplicationIDs) > 100 || !normalizeIDs(request.ApplicationIDs) {
		writeError(c, http.StatusUnprocessableEntity, "invalid_finalist_rejection", "Select between 1 and 100 valid applications and enter a rejection reason.")
		return
	}
	seen := make(map[string]struct{}, len(request.ApplicationIDs))
	for _, id := range request.ApplicationIDs {
		if _, duplicate := seen[id]; duplicate {
			writeError(c, http.StatusUnprocessableEntity, "invalid_finalist_rejection", "Select each application only once.")
			return
		}
		seen[id] = struct{}{}
	}
	items, err := h.repo.RejectFinalists(c.Request.Context(), viewer.CompanyID, postingID, request.ApplicationIDs, reason)
	writeFinalistRejectionResult(c, items, err)
}

func writeFinalistRejectionResult(c *gin.Context, result any, err error) {
	switch {
	case errors.Is(err, database.ErrFinalistRejectionNotFound):
		writeError(c, http.StatusNotFound, "finalist_rejection_not_found", err.Error())
	case errors.Is(err, database.ErrFinalistRejectionConflict):
		writeError(c, http.StatusConflict, "finalist_rejection_conflict", err.Error())
	default:
		writeOfferResult(c, http.StatusOK, result, err)
	}
}
