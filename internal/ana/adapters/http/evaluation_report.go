package http

import (
	"errors"
	"net/http"
	"regexp"

	"github.com/CSCE-3701-Amara/amara/internal/ana/application"
	"github.com/CSCE-3701-Amara/amara/internal/ana/domain"
	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	authports "github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/gin-gonic/gin"
)

var reportApplicationID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func RegisterEvaluationReports(v1 *gin.RouterGroup, reports *application.EvaluationReports, sessions authports.SessionValidator) {
	group := v1.Group("/applications/:application_id/evaluation-report",
		authhttp.CompanyAuth(sessions, writeReportError), func(c *gin.Context) {
			c.Header("Cache-Control", "private, no-store")
			if !reportApplicationID.MatchString(c.Param("application_id")) {
				c.Abort()
				writeReportError(c, http.StatusBadRequest, "invalid_application", "The application ID is invalid.")
				return
			}
			c.Next()
		})
	group.POST("", func(c *gin.Context) {
		identity, _ := authhttp.Identity(c)
		applicationID := c.Param("application_id")
		format := c.DefaultQuery("format", "pdf")
		if format != "pdf" && format != "json" {
			writeReportError(c, http.StatusBadRequest, "invalid_report_format", "The report format must be pdf or json.")
			return
		}
		if format == "json" {
			data, err := reports.GenerateJSON(c.Request.Context(), identity.AccountID, applicationID)
			if err != nil {
				writeReportGenerationError(c, err)
				return
			}
			c.Header("Content-Disposition", `attachment; filename="candidate-evaluation.json"`)
			c.Data(http.StatusOK, "application/json", data)
			return
		}
		data, err := reports.Generate(c.Request.Context(), identity.AccountID, applicationID)
		switch {
		case err == nil:
			c.Header("Content-Disposition", `attachment; filename="candidate-evaluation.pdf"`)
			c.Data(http.StatusOK, "application/pdf", data)
		case errors.Is(err, application.ErrReportRender):
			writeReportError(c, http.StatusServiceUnavailable, "report_generation_failed", "The evaluation report could not be generated.")
		default:
			writeReportGenerationError(c, err)
		}
	})
	group.GET("/notification", func(c *gin.Context) {
		identity, _ := authhttp.Identity(c)
		failedAt, err := reports.FailureAt(c.Request.Context(), identity.AccountID, c.Param("application_id"))
		switch {
		case err == nil:
			c.JSON(http.StatusOK, gin.H{"failedAt": failedAt})
		case errors.Is(err, domain.ErrReportNotFound):
			writeReportError(c, http.StatusNotFound, "application_not_found", "The application is unavailable.")
		default:
			writeReportError(c, http.StatusInternalServerError, "report_unavailable", "The report notification is temporarily unavailable.")
		}
	})
}

func writeReportGenerationError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrReportNotFound):
		writeReportError(c, http.StatusNotFound, "application_not_found", "The application is unavailable.")
	case errors.Is(err, domain.ErrReportMetricsPending):
		writeReportError(c, http.StatusConflict, "metrics_pending", "The submitted coding assessments must be scored before export.")
	case errors.Is(err, domain.ErrReportIntegrityReview):
		writeReportError(c, http.StatusConflict, "integrity_review_required", "Complete the assessment integrity review before export.")
	case errors.Is(err, application.ErrReportRender):
		writeReportError(c, http.StatusServiceUnavailable, "report_generation_failed", "The evaluation report could not be generated.")
	default:
		writeReportError(c, http.StatusInternalServerError, "report_unavailable", "The evaluation report is temporarily unavailable.")
	}
}

func writeReportError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"error": gin.H{"code": code, "message": message}})
}
