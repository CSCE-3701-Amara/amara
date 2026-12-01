package http

import (
	"errors"
	"net/http"
	"strconv"

	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/CSCE-3701-Amara/amara/internal/notify/adapters/database"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

type Handler struct {
	repo     *database.Repository
	sessions ports.SessionValidator
}

func NewHandler(repo *database.Repository, sessions ports.SessionValidator) *Handler {
	return &Handler{repo: repo, sessions: sessions}
}

func (h *Handler) RegisterRoutes(v1 *gin.RouterGroup) {
	auth := authhttp.AuthenticatedAuth(h.sessions)
	v1.GET("/notifications", auth, h.list)
	v1.POST("/notifications/read-all", auth, h.markAllRead)
	v1.POST("/notifications/:notificationId/read", auth, h.markRead)
}

func (h *Handler) list(c *gin.Context) {
	identity, ok := authhttp.Identity(c)
	if !ok || !supportedAccount(identity.AccountType) {
		writeError(c, http.StatusForbidden, "forbidden", "This account cannot access notifications.")
		return
	}
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if err != nil || limit < 1 || limit > 100 {
		writeError(c, http.StatusBadRequest, "invalid_limit", "Limit must be between 1 and 100.")
		return
	}
	offset, err := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if err != nil || offset < 0 {
		writeError(c, http.StatusBadRequest, "invalid_offset", "Offset must be zero or greater.")
		return
	}
	page, err := h.repo.List(c.Request.Context(), identity, limit, offset)
	if err != nil {
		writeError(c, http.StatusInternalServerError, "notification_unavailable", "Notifications are temporarily unavailable.")
		return
	}
	c.JSON(http.StatusOK, page)
}

func (h *Handler) markRead(c *gin.Context) {
	identity, ok := authhttp.Identity(c)
	if !ok || !supportedAccount(identity.AccountType) {
		writeError(c, http.StatusForbidden, "forbidden", "This account cannot access notifications.")
		return
	}
	var id pgtype.UUID
	if err := id.Scan(c.Param("notificationId")); err != nil || !id.Valid {
		writeError(c, http.StatusBadRequest, "invalid_notification_id", "A valid notification ID is required.")
		return
	}
	if err := h.repo.MarkRead(c.Request.Context(), identity, c.Param("notificationId")); err != nil {
		if errors.Is(err, database.ErrNotFound) {
			writeError(c, http.StatusNotFound, "notification_not_found", "This notification is not available.")
			return
		}
		writeError(c, http.StatusInternalServerError, "notification_unavailable", "The notification could not be updated.")
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) markAllRead(c *gin.Context) {
	identity, ok := authhttp.Identity(c)
	if !ok || !supportedAccount(identity.AccountType) {
		writeError(c, http.StatusForbidden, "forbidden", "This account cannot access notifications.")
		return
	}
	if err := h.repo.MarkAllRead(c.Request.Context(), identity); err != nil {
		writeError(c, http.StatusInternalServerError, "notification_unavailable", "Notifications could not be updated.")
		return
	}
	c.Status(http.StatusNoContent)
}

func supportedAccount(accountType domain.AccountType) bool {
	return accountType == domain.AccountTypeCandidate || accountType == domain.AccountTypeCompany || accountType == domain.AccountTypeInterviewer
}

func writeError(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": gin.H{"code": code, "message": message}})
}
