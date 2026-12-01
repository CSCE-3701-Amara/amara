package http

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"

	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	authports "github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
	"github.com/CSCE-3701-Amara/amara/internal/invw/ports"
)

type PipelineHandler struct {
	repo       *database.PipelineRepository
	sessions   authports.SessionValidator
	modules    *database.ModuleRepository
	assistance ports.AssistanceProvider
}

func NewPipelineHandler(repo *database.PipelineRepository, sessions authports.SessionValidator) *PipelineHandler {
	return &PipelineHandler{repo: repo, sessions: sessions}
}

func NewPipelineHandlerWithAssistance(repo *database.PipelineRepository, modules *database.ModuleRepository, sessions authports.SessionValidator, assistance ports.AssistanceProvider) *PipelineHandler {
	return &PipelineHandler{repo: repo, modules: modules, sessions: sessions, assistance: assistance}
}

func (h *PipelineHandler) RegisterRoutes(v1 *gin.RouterGroup) {
	company := authhttp.CompanyAuth(h.sessions, writeError)
	v1.POST("/pipeline-versions/:versionId/graph/validate", company, h.validateGraph)
	v1.POST("/jobs/:id/pipeline/ai-draft", company, h.draftGraphWithAI)
	v1.GET("/pipeline-versions/:versionId/graph", company, h.graph(false))
	v1.PUT("/pipeline-versions/:versionId/graph", company, h.graph(true))
	v1.GET("/jobs/:id/pipeline", company, h.get)
	v1.POST("/jobs/:id/pipeline/draft", company, h.newDraft)
	v1.POST("/jobs/:id/pipeline", company, h.create)
	v1.GET("/pipeline-versions/:versionId/stages", company, h.stages)
	v1.PUT("/pipeline-versions/:versionId/stages", company, h.replaceStages)
	v1.GET("/pipeline-versions/:versionId/migration-preview", company, h.migrationPreview)
	v1.POST("/pipeline-versions/:versionId/publish", company, h.publish)
	v1.GET("/pipelines/:pipelineId", company, h.getPolicy)
	v1.PATCH("/pipelines/:pipelineId", company, h.updatePolicy)
}

func (h *PipelineHandler) getPolicy(c *gin.Context) {
	id, ok := pipelineID(c, "pipelineId")
	if !ok {
		return
	}
	identity, _ := authhttp.Identity(c)
	policy, err := h.repo.GetPolicy(c.Request.Context(), identity.CompanyID, id)
	writePipelineResult(c, http.StatusOK, policy, err)
}

func (h *PipelineHandler) updatePolicy(c *gin.Context) {
	id, ok := pipelineID(c, "pipelineId")
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	var fields map[string]json.RawMessage
	if c.ShouldBindJSON(&fields) != nil || len(fields) == 0 {
		writeError(c, http.StatusBadRequest, "invalid_pipeline_policy", "Provide at least one pipeline policy field.")
		return
	}
	var update domain.PipelinePolicyUpdate
	for name, raw := range fields {
		switch name {
		case "anonymityEnabled":
			var value bool
			if json.Unmarshal(raw, &value) != nil {
				writeError(c, http.StatusBadRequest, "invalid_pipeline_policy", "Anonymity must be true or false.")
				return
			}
			update.AnonymityEnabled = &value
		case "identityRevealPoint":
			update.IdentityRevealSet = true
			if string(raw) != "null" {
				var value string
				if json.Unmarshal(raw, &value) != nil {
					writeError(c, http.StatusBadRequest, "invalid_pipeline_policy", "Identity reveal point must be stage, finalist, or null.")
					return
				}
				update.IdentityRevealPoint = &value
			}
		case "revealStageId":
			update.RevealStageSet = true
			if string(raw) != "null" {
				var value string
				if json.Unmarshal(raw, &value) != nil {
					writeError(c, http.StatusBadRequest, "invalid_pipeline_policy", "Reveal stage ID must be a UUID or null.")
					return
				}
				ids := []string{value}
				if !normalizeIDs(ids) {
					writeError(c, http.StatusBadRequest, "invalid_pipeline_policy", "Reveal stage ID must be a UUID or null.")
					return
				}
				value = ids[0]
				update.RevealStageID = &value
			}
		case "rejectionFeedbackMode":
			var value string
			if json.Unmarshal(raw, &value) != nil {
				writeError(c, http.StatusBadRequest, "invalid_pipeline_policy", "Choose a supported rejection-feedback mode.")
				return
			}
			update.RejectionFeedbackMode = &value
		default:
			writeError(c, http.StatusBadRequest, "invalid_pipeline_policy", "The request contains an unknown or read-only field.")
			return
		}
	}
	identity, _ := authhttp.Identity(c)
	policy, err := h.repo.UpdatePolicy(c.Request.Context(), identity.CompanyID, id, update)
	writePipelineResult(c, http.StatusOK, policy, err)
}

func (h *PipelineHandler) publish(c *gin.Context) {
	id, ok := pipelineID(c, "versionId")
	if !ok {
		return
	}
	identity, _ := authhttp.Identity(c)
	var body struct {
		Revision *int64 `json:"revision"`
	}
	if c.Request.ContentLength != 0 {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
		if err := c.ShouldBindJSON(&body); err != nil {
			writeError(c, 400, "invalid_graph", "Invalid publication request.")
			return
		}
	}
	if err := h.repo.PublishRevision(c.Request.Context(), identity.CompanyID, id, body.Revision); err != nil {
		var validation *database.GraphValidationError
		if errors.As(err, &validation) {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"code": "graph_validation", "detail": validation.Error(), "issues": validation.Issues})
			return
		}
		if errors.Is(err, database.ErrGraphConflict) {
			writeError(c, 409, "graph_conflict", err.Error())
			return
		}
		writePipelineResult(c, http.StatusNoContent, nil, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *PipelineHandler) migrationPreview(c *gin.Context) {
	version, ok := pipelineID(c, "versionId")
	if !ok {
		return
	}
	identity, _ := authhttp.Identity(c)
	preview, err := h.repo.MigrationPreview(c.Request.Context(), identity.CompanyID, version)
	writePipelineResult(c, http.StatusOK, preview, err)
}

func (h *PipelineHandler) get(c *gin.Context) {
	id, ok := pipelineID(c, "id")
	if !ok {
		return
	}
	identity, _ := authhttp.Identity(c)
	pipeline, err := h.repo.Get(c.Request.Context(), identity.CompanyID, id)
	writePipelineResult(c, http.StatusOK, pipeline, err)
}

func (h *PipelineHandler) create(c *gin.Context) {
	id, ok := pipelineID(c, "id")
	if !ok {
		return
	}
	identity, _ := authhttp.Identity(c)
	pipeline, err := h.repo.Create(c.Request.Context(), identity.CompanyID, id)
	if err == nil {
		c.Header("Location", "/v1/jobs/"+id+"/pipeline")
	}
	writePipelineResult(c, http.StatusCreated, pipeline, err)
}

func (h *PipelineHandler) stages(c *gin.Context) {
	id, ok := pipelineID(c, "versionId")
	if !ok {
		return
	}
	identity, _ := authhttp.Identity(c)
	stages, err := h.repo.Stages(c.Request.Context(), identity.CompanyID, id)
	writePipelineResult(c, http.StatusOK, stages, err)
}

func (h *PipelineHandler) replaceStages(c *gin.Context) {
	id, ok := pipelineID(c, "versionId")
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
	var stages []domain.Stage
	if err := c.ShouldBindJSON(&stages); err != nil || stages == nil {
		writeError(c, http.StatusBadRequest, "invalid_pipeline", "An ordered JSON array of stages is required.")
		return
	}
	for _, stage := range stages {
		if !normalizeIDs(stage.ModuleIDs) || !normalizeIDs(stage.GraderIDs) || (stage.Interview != nil && !normalizeIDs(stage.Interview.InterviewerIDs)) {
			writeError(c, http.StatusUnprocessableEntity, "invalid_pipeline", "Module and interviewer IDs must be UUIDs.")
			return
		}
	}
	identity, _ := authhttp.Identity(c)
	stages, err := h.repo.ReplaceStages(c.Request.Context(), identity.CompanyID, id, stages)
	writePipelineResult(c, http.StatusOK, stages, err)
}

func pipelineID(c *gin.Context, param string) (string, bool) {
	var id pgtype.UUID
	if err := id.Scan(c.Param(param)); err != nil || !id.Valid {
		writeError(c, http.StatusBadRequest, "invalid_pipeline_id", "The resource ID must be a UUID.")
		return "", false
	}
	return id.String(), true
}

func normalizeIDs(ids []string) bool {
	for i, raw := range ids {
		var id pgtype.UUID
		if err := id.Scan(raw); err != nil || !id.Valid {
			return false
		}
		ids[i] = id.String()
	}
	return true
}

func writePipelineResult(c *gin.Context, status int, result any, err error) {
	var invalid *domain.InvalidPipelineError
	switch {
	case err == nil:
		c.JSON(status, result)
	case errors.Is(err, domain.ErrPipelineNotFound):
		writeError(c, http.StatusNotFound, "pipeline_not_found", err.Error())
	case errors.Is(err, domain.ErrPipelineExists):
		writeError(c, http.StatusConflict, "pipeline_exists", err.Error())
	case errors.Is(err, domain.ErrPipelineLocked):
		writeError(c, http.StatusConflict, "pipeline_locked", err.Error())
	case errors.Is(err, domain.ErrPipelinePolicyConflict):
		writeError(c, http.StatusConflict, "pipeline_policy_conflict", err.Error())
	case errors.As(err, &invalid):
		writeError(c, http.StatusUnprocessableEntity, "invalid_pipeline", invalid.Reason)
	default:
		slog.ErrorContext(c.Request.Context(), "pipeline request failed", "error", err)
		writeError(c, http.StatusInternalServerError, "internal_error", "The pipeline request failed.")
	}
}

func (h *PipelineHandler) newDraft(c *gin.Context) {
	id, ok := pipelineID(c, "id")
	if !ok {
		return
	}
	identity, _ := authhttp.Identity(c)
	d, err := h.repo.NewDraft(c.Request.Context(), identity.CompanyID, id)
	writePipelineResult(c, http.StatusCreated, d, err)
}
