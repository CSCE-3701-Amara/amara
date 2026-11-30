package http

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/CSCE-3701-Amara/amara/internal/ana/adapters/database"
	"github.com/CSCE-3701-Amara/amara/internal/ana/domain"
	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	authports "github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/gin-gonic/gin"
)

func RegisterIDETelemetry(v1 *gin.RouterGroup, telemetry *database.IDETelemetry, sessions authports.SessionValidator) {
	attempt := v1.Group("/assessment-attempts/:attemptId/ide-telemetry",
		authhttp.CandidateAuthWithErrorWriter(sessions, writeTelemetryError),
		func(c *gin.Context) {
			if !domain.IsTelemetryID(c.Param("attemptId")) {
				writeTelemetryError(c, http.StatusBadRequest, "invalid_attempt", "The attempt ID is invalid.")
				c.Abort()
				return
			}
			c.Next()
		},
	)
	attempt.GET("/consent", func(c *gin.Context) {
		identity, _ := authhttp.Identity(c)
		enabled, err := telemetry.Consent(c.Request.Context(), identity.AccountID, c.Param("attemptId"))
		if err == nil {
			c.JSON(http.StatusOK, gin.H{"enabled": enabled, "noticeVersion": domain.TelemetryNoticeVersion})
			return
		}
		writeTelemetryResult(c, err)
	})
	attempt.PUT("/consent", func(c *gin.Context) {
		var body struct {
			Enabled       *bool `json:"enabled"`
			NoticeVersion int   `json:"noticeVersion"`
		}
		if !decodeTelemetry(c, &body) || body.Enabled == nil || body.NoticeVersion != domain.TelemetryNoticeVersion {
			writeTelemetryError(c, http.StatusBadRequest, "invalid_consent", "A decision for the current telemetry notice is required.")
			return
		}
		identity, _ := authhttp.Identity(c)
		writeTelemetryResult(c, telemetry.SetConsent(c.Request.Context(), identity.AccountID, c.Param("attemptId"), *body.Enabled))
	})
	attempt.POST("/events", func(c *gin.Context) {
		var body struct {
			Events []domain.IDEEvent `json:"events"`
		}
		if !decodeTelemetry(c, &body) || len(body.Events) == 0 || len(body.Events) > domain.MaxTelemetryBatch {
			writeTelemetryError(c, http.StatusBadRequest, "invalid_events", "Send between 1 and 32 metadata events.")
			return
		}
		for _, event := range body.Events {
			if !event.IsValid() {
				writeTelemetryError(c, http.StatusBadRequest, "invalid_event", "An event failed validation.")
				return
			}
		}
		identity, _ := authhttp.Identity(c)
		writeTelemetryResult(c, telemetry.Ingest(c.Request.Context(), identity.AccountID, c.Param("attemptId"), body.Events))
	})
}

func decodeTelemetry(c *gin.Context, target any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(target) == nil && decoder.Decode(new(any)) == io.EOF
}

func writeTelemetryResult(c *gin.Context, err error) {
	switch {
	case err == nil:
		c.Status(http.StatusNoContent)
	case errors.Is(err, database.ErrTelemetryUnavailable):
		writeTelemetryError(c, http.StatusConflict, "telemetry_unavailable", "IDE telemetry is unavailable for this attempt.")
	default:
		writeTelemetryError(c, http.StatusInternalServerError, "telemetry_error", "IDE telemetry is temporarily unavailable.")
	}
}

func writeTelemetryError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"error": gin.H{"code": code, "message": message}})
}
