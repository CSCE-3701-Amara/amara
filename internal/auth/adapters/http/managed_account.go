package http

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/CSCE-3701-Amara/amara/internal/auth/application"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
)

func RegisterManagedAccountRoutes(group *gin.RouterGroup, validator ports.SessionValidator, accounts ports.ManagedAccountRepository, credentials *application.ManagedCredentialService) {
	admin := group.Group("/admin/accounts", SystemAdminAuth(validator))
	admin.GET("", func(c *gin.Context) {
		accountType := domain.AccountType(c.Query("accountType"))
		if !domain.IsManagedAccountType(accountType) {
			writeProblem(c.Writer, http.StatusBadRequest, "invalid_account_type", "accountType must be candidate, interviewer or company.")
			return
		}
		limit, offset, err := profilePagination(c)
		if err != nil {
			writeProblem(c.Writer, http.StatusBadRequest, "invalid_pagination", "limit must be between 1 and 100 and offset must be non-negative.")
			return
		}
		data, total, err := accounts.ListManagedAccounts(c.Request.Context(), accountType, strings.TrimSpace(c.Query("search")), limit, offset)
		if err != nil {
			writeProblem(c.Writer, http.StatusInternalServerError, "internal_error", "An internal server error occurred.")
			return
		}
		writeJSON(c.Writer, http.StatusOK, gin.H{
			"data":       data,
			"pagination": gin.H{"limit": limit, "offset": offset, "total": total},
		})
	})
	admin.GET("/:accountType/:accountId", func(c *gin.Context) {
		accountType, id, ok := managedAccountPath(c)
		if !ok {
			return
		}
		account, err := accounts.GetManagedAccount(c.Request.Context(), accountType, id)
		if errors.Is(err, domain.ErrManagedAccountNotFound) {
			writeProblem(c.Writer, http.StatusNotFound, "account_not_found", "Account not found.")
			return
		}
		if err != nil {
			writeProblem(c.Writer, http.StatusInternalServerError, "internal_error", "An internal server error occurred.")
			return
		}
		writeJSON(c.Writer, http.StatusOK, account)
	})

	admin.POST("/:accountType/:accountId/actions", func(c *gin.Context) {
		accountType, id, ok := managedAccountPath(c)
		if !ok {
			return
		}
		identity, ok := Identity(c)
		cookie, err := c.Request.Cookie(sessionCookieName)
		if !ok || err != nil {
			writeProblem(c.Writer, http.StatusUnauthorized, "authentication_required", "Authentication is required.")
			return
		}
		var input struct {
			Action domain.ManagedAccountAction `json:"action"`
			Reason string                      `json:"reason"`
		}
		if !decodeProfileRequest(c.Writer, c.Request, &input) {
			return
		}
		reason := strings.TrimSpace(input.Reason)
		if !input.Action.Valid() || reason == "" {
			writeProblem(c.Writer, http.StatusUnprocessableEntity, "invalid_account_action", "An account action and reason are required.")
			return
		}
		var account domain.ManagedAccount
		if input.Action == domain.ManagedAccountResetCredentials {
			account, err = credentials.Reset(c.Request.Context(), identity.AccountID, cookie.Value, accountType, id, reason)
		} else {
			account, err = accounts.AdministerAccount(c.Request.Context(), identity.AccountID, cookie.Value, accountType, id, input.Action, reason)
		}
		switch {
		case errors.Is(err, domain.ErrInvalidSession):
			writeProblem(c.Writer, http.StatusUnauthorized, "authentication_required", "Authentication is required.")
		case errors.Is(err, domain.ErrManagedAccountNotFound):
			writeProblem(c.Writer, http.StatusNotFound, "account_not_found", "Account not found.")
		case errors.Is(err, domain.ErrCredentialDelivery):
			writeProblem(c.Writer, http.StatusServiceUnavailable, "credential_delivery_failed", "The credential code could not be sent.")
		case errors.Is(err, domain.ErrCompanyBanUnavailable):
			writeProblem(c.Writer, http.StatusServiceUnavailable, "company_ban_unavailable", "Company ban and unban are temporarily unavailable.")
		case errors.Is(err, domain.ErrManagedAccountTransition):
			writeProblem(c.Writer, http.StatusConflict, "invalid_account_transition", "The account is not in a state that permits this action.")
		case err != nil:
			writeProblem(c.Writer, http.StatusInternalServerError, "internal_error", "An internal server error occurred.")
		default:
			writeJSON(c.Writer, http.StatusOK, account)
		}
	})
}

func managedAccountPath(c *gin.Context) (domain.AccountType, string, bool) {
	accountType := domain.AccountType(c.Param("accountType"))
	if !domain.IsManagedAccountType(accountType) {
		writeProblem(c.Writer, http.StatusBadRequest, "invalid_account_type", "accountType must be candidate, interviewer or company.")
		return "", "", false
	}
	var id pgtype.UUID
	if err := id.Scan(c.Param("accountId")); err != nil || !id.Valid {
		writeProblem(c.Writer, http.StatusBadRequest, "invalid_account_id", "accountId must be a UUID.")
		return "", "", false
	}
	return accountType, id.String(), true
}
