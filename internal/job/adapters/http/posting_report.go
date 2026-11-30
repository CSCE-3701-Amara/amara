package http

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/CSCE-3701-Amara/amara/internal/job/application"
	httpserver "github.com/CSCE-3701-Amara/amara/internal/platform/http"
)

type PostingReportHandler struct {
	report    *application.PostingReport
	adminAuth gin.HandlerFunc
}

func NewPostingReportHandler(report *application.PostingReport, adminAuth gin.HandlerFunc) *PostingReportHandler {
	return &PostingReportHandler{report: report, adminAuth: adminAuth}
}

func (h *PostingReportHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.GET("/admin/reports/job-postings", h.adminAuth, h.getReport)
}

func (h *PostingReportHandler) getReport(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	ctx := c.Request.Context()
	counts, err := h.report.CountByStatus(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "generate job posting report", "request_id", httpserver.RequestID(ctx), "error", err)
		httpserver.WriteProblem(c, httpserver.ProblemDetails{
			Status: http.StatusInternalServerError,
			Code:   "posting_report_unavailable",
			Detail: "The job posting report could not be generated.",
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{"countsByStatus": counts})
}
