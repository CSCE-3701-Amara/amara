package http

import (
	"errors"
	"net/http"

	"github.com/CSCE-3701-Amara/amara/internal/ana/adapters/database"
	"github.com/CSCE-3701-Amara/amara/internal/ana/domain"
	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	authports "github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/gin-gonic/gin"
)

func RegisterIntegrityReviews(v1 *gin.RouterGroup, telemetry *database.IDETelemetry, sessions authports.SessionValidator) {
	reviews := v1.Group("/assessment-integrity-reviews", authhttp.CompanyAuth(sessions, writeTelemetryError))
	reviews.GET("", func(c *gin.Context) {
		identity, _ := authhttp.Identity(c)
		items, err := telemetry.ListIntegrityReviews(c.Request.Context(), identity.AccountID)
		if err != nil {
			writeTelemetryResult(c, err)
			return
		}
		if items == nil {
			items = []database.IntegrityReview{}
		}
		c.JSON(http.StatusOK, items)
	})
	reviews.POST("/:attemptId/review", func(c *gin.Context) {
		attemptID := c.Param("attemptId")
		if !domain.IsTelemetryID(attemptID) {
			writeTelemetryError(c, http.StatusBadRequest, "invalid_attempt", "The attempt ID is invalid.")
			return
		}
		identity, _ := authhttp.Identity(c)
		err := telemetry.MarkIntegrityReviewed(c.Request.Context(), identity.AccountID, attemptID)
		if errors.Is(err, database.ErrTelemetryUnavailable) {
			writeTelemetryError(c, http.StatusNotFound, "review_not_found", "The integrity review is unavailable.")
			return
		}
		writeTelemetryResult(c, err)
	})
}
