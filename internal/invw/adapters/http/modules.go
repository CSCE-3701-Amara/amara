package http

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"

	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	authports "github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
	"github.com/CSCE-3701-Amara/amara/internal/invw/ports"
	httpserver "github.com/CSCE-3701-Amara/amara/internal/platform/http"
)

type ModuleHandler struct {
	repo       *database.ModuleRepository
	sessions   authports.SessionValidator
	assistance ports.AssistanceProvider
}

func NewModuleHandler(repo *database.ModuleRepository, sessions authports.SessionValidator) *ModuleHandler {
	return &ModuleHandler{repo: repo, sessions: sessions}
}

func NewModuleHandlerWithAssistance(repo *database.ModuleRepository, sessions authports.SessionValidator, assistance ports.AssistanceProvider) *ModuleHandler {
	return &ModuleHandler{repo: repo, sessions: sessions, assistance: assistance}
}

func (h *ModuleHandler) RegisterRoutes(v1 *gin.RouterGroup) {
	group := v1.Group("/modules", authhttp.CompanyAuth(h.sessions, writeError))
	group.GET("", h.list(false, ownModuleCompany))
	group.GET("/library", h.list(true, ownModuleCompany))
	group.GET("/library/problems", h.problems)
	group.GET("/bank/questions", h.questions)
	group.POST("/bank/questions", h.questionSave(false))
	group.PUT("/bank/questions/:id", h.questionSave(true))
	group.POST("/bank/questions/:id/publish", h.questionPublish)
	group.DELETE("/bank/questions/:id", h.questionArchive)
	group.GET("/bank/assistance-capabilities", h.assistanceCapabilities)
	group.POST("/bank/assistance/behavioral-drafts", h.draftBehavioralQuestions)
	group.POST("/bank/assistance/coding-recommendations", h.recommendCodingProblems)
	group.POST("", h.save(false, ownModuleCompany))
	group.GET("/:id", h.moduleAction("get", ownModuleCompany))
	group.PUT("/:id", h.save(true, ownModuleCompany))
	group.POST("/:id/publish", h.moduleAction("publish", ownModuleCompany))
	group.POST("/:id/copy", h.moduleAction("copy", ownModuleCompany))
}

func (h *ModuleHandler) assistanceCapabilities(c *gin.Context) {
	enabled := h.assistance != nil
	c.JSON(http.StatusOK, gin.H{"schemaVersion": "v1", "behavioralDrafting": enabled, "codingRecommendations": enabled, "pipelineGraphDrafting": enabled, "responseReview": enabled, "candidateOptInRequired": true, "mode": "demo"})
}

func (h *ModuleHandler) questions(c *gin.Context) {
	identity, _ := authhttp.Identity(c)
	items, err := h.repo.ListQuestions(c.Request.Context(), identity.CompanyID, c.Query("type"), c.Query("q"))
	writeResult(c, http.StatusOK, items, err)
}

func (h *ModuleHandler) questionSave(update bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
		var item database.QuestionVersion
		if err := c.ShouldBindJSON(&item); err != nil {
			writeError(c, http.StatusBadRequest, "invalid_question", "A valid question definition is required.")
			return
		}
		item.Title = strings.TrimSpace(item.Title)
		if item.Title == "" || len([]rune(item.Title)) > 200 {
			writeError(c, http.StatusUnprocessableEntity, "invalid_question", "A question title is required and must be 200 characters or fewer.")
			return
		}
		if item.Tags == nil {
			item.Tags = []string{}
		}
		if len(item.Tags) > 20 {
			writeError(c, http.StatusUnprocessableEntity, "invalid_question", "A question can have no more than 20 tags.")
			return
		}
		for index := range item.Tags {
			item.Tags[index] = strings.TrimSpace(item.Tags[index])
			if len([]rune(item.Tags[index])) > 80 {
				writeError(c, http.StatusUnprocessableEntity, "invalid_question", "Question tags must be 80 characters or fewer.")
				return
			}
		}
		if err := item.Definition.ValidateForAssessment(item.Type); err != nil {
			writeError(c, http.StatusUnprocessableEntity, "invalid_question", err.Error())
			return
		}
		identity, _ := authhttp.Identity(c)
		var saved database.QuestionVersion
		var err error
		if update {
			id, ok := moduleID(c)
			if !ok {
				return
			}
			saved, err = h.repo.UpdateQuestion(c.Request.Context(), identity.CompanyID, id, item.Revision, item)
		} else {
			saved, err = h.repo.CreateQuestion(c.Request.Context(), identity.CompanyID, item)
		}
		status := http.StatusOK
		if !update {
			status = http.StatusCreated
		}
		writeResult(c, status, saved, err)
	}
}

func (h *ModuleHandler) questionPublish(c *gin.Context) {
	id, ok := moduleID(c)
	if !ok {
		return
	}
	identity, _ := authhttp.Identity(c)
	revision, err := strconv.Atoi(c.Query("revision"))
	if err != nil || revision < 1 {
		writeError(c, http.StatusBadRequest, "invalid_revision", "A valid question revision is required.")
		return
	}
	err = h.repo.PublishQuestion(c.Request.Context(), identity.CompanyID, id, revision)
	writeResult(c, http.StatusOK, gin.H{"id": id, "revision": revision, "published": err == nil}, err)
}

func (h *ModuleHandler) questionArchive(c *gin.Context) {
	id, ok := moduleID(c)
	if !ok {
		return
	}
	identity, _ := authhttp.Identity(c)
	err := h.repo.ArchiveQuestion(c.Request.Context(), identity.CompanyID, id)
	if err != nil {
		writeResult(c, http.StatusOK, nil, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// RegisterAdminRoutes mounts module management on a system-admin router.
func (h *ModuleHandler) RegisterAdminRoutes(admin *gin.RouterGroup) {
	group := admin.Group("/companies/:companyId/modules")
	group.GET("", h.list(false, adminModuleCompany))
	group.POST("", h.save(false, adminModuleCompany))
	group.GET("/:id", h.moduleAction("get", adminModuleCompany))
	group.PUT("/:id", h.save(true, adminModuleCompany))
	group.DELETE("/:id", h.moduleAction("delete", adminModuleCompany))
}

func ownModuleCompany(c *gin.Context) (string, bool) {
	identity, _ := authhttp.Identity(c)
	return identity.CompanyID, true
}

func adminModuleCompany(c *gin.Context) (string, bool) {
	var id pgtype.UUID
	if err := id.Scan(c.Param("companyId")); err != nil || !id.Valid {
		writeError(c, http.StatusBadRequest, "invalid_company_id", "The company ID must be a UUID.")
		return "", false
	}
	return id.String(), true
}

func (h *ModuleHandler) list(library bool, resolveCompany func(*gin.Context) (string, bool)) gin.HandlerFunc {
	return func(c *gin.Context) {
		company, ok := resolveCompany(c)
		if !ok {
			return
		}
		items, err := h.repo.List(c.Request.Context(), company, library)
		writeResult(c, http.StatusOK, items, err)
	}
}

func (h *ModuleHandler) problems(c *gin.Context) {
	identity, _ := authhttp.Identity(c)
	items, err := h.repo.Problems(c.Request.Context(), identity.CompanyID)
	writeResult(c, http.StatusOK, items, err)
}

func (h *ModuleHandler) save(update bool, resolveCompany func(*gin.Context) (string, bool)) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
		var definition domain.Definition
		if err := c.ShouldBindJSON(&definition); err != nil {
			writeError(c, http.StatusBadRequest, "invalid_module", "A valid module definition is required.")
			return
		}
		if err := definition.ValidateDraft(); err != nil {
			writeError(c, http.StatusUnprocessableEntity, "invalid_module", err.Error())
			return
		}
		if definition.Library != nil {
			definition.Library.Pool = nil
		}
		company, ok := resolveCompany(c)
		if !ok {
			return
		}
		ctx := c.Request.Context()
		if update {
			id, ok := moduleID(c)
			if !ok {
				return
			}
			module, err := h.repo.Update(ctx, company, id, definition)
			writeResult(c, http.StatusOK, module, err)
			return
		}
		module, err := h.repo.Create(ctx, company, definition)
		if err == nil {
			c.Header("Location", strings.TrimSuffix(c.Request.URL.Path, "/")+"/"+module.ID)
		}
		writeResult(c, http.StatusCreated, module, err)
	}
}

func (h *ModuleHandler) moduleAction(action string, resolveCompany func(*gin.Context) (string, bool)) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := moduleID(c)
		if !ok {
			return
		}
		company, ok := resolveCompany(c)
		if !ok {
			return
		}
		ctx := c.Request.Context()
		switch action {
		case "get":
			module, err := h.repo.Get(ctx, company, id)
			writeResult(c, http.StatusOK, module, err)
		case "publish":
			module, err := h.repo.Publish(ctx, company, id)
			writeResult(c, http.StatusOK, module, err)
		case "copy":
			module, err := h.repo.Copy(ctx, company, id)
			writeResult(c, http.StatusCreated, module, err)
		case "delete":
			writeResult(c, http.StatusNoContent, nil, h.repo.Delete(ctx, company, id))
		}
	}
}

func moduleID(c *gin.Context) (string, bool) {
	id := c.Param("id")
	var uuid pgtype.UUID
	if err := uuid.Scan(id); err != nil || !uuid.Valid {
		writeError(c, http.StatusBadRequest, "invalid_module_id", "The module ID must be a UUID.")
		return "", false
	}
	return uuid.String(), true
}

func writeResult(c *gin.Context, status int, result any, err error) {
	var invalid *domain.InvalidModuleError
	switch {
	case err == nil && status == http.StatusNoContent:
		c.Status(status)
	case err == nil:
		if module, ok := result.(domain.Module); ok && status == http.StatusCreated && c.Writer.Header().Get("Location") == "" {
			c.Header("Location", "/v1/modules/"+module.ID)
		}
		c.JSON(status, result)
	case errors.Is(err, domain.ErrModuleNotFound):
		writeError(c, http.StatusNotFound, "module_not_found", "The requested test module was not found.")
	case errors.Is(err, domain.ErrModuleInUse):
		writeError(c, http.StatusConflict, "module_in_use", "A referenced module cannot be deleted.")
	case errors.Is(err, domain.ErrModuleLocked):
		writeError(c, http.StatusConflict, "module_locked", err.Error())
	case errors.As(err, &invalid):
		writeError(c, http.StatusUnprocessableEntity, "invalid_module", invalid.Reason)
	default:
		slog.ErrorContext(c.Request.Context(), "test module request failed", "error", err)
		writeError(c, http.StatusInternalServerError, "internal_error", "The test module request failed.")
	}
}

func writeError(c *gin.Context, status int, code, message string) {
	httpserver.WriteProblem(c, httpserver.ProblemDetails{Status: status, Code: code, Detail: message})
}
