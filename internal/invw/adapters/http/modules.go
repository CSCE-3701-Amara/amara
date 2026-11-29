package http

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"

	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	authports "github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
	httpserver "github.com/CSCE-3701-Amara/amara/internal/platform/http"
)

type ModuleHandler struct {
	repo     *database.ModuleRepository
	sessions authports.SessionValidator
}

func NewModuleHandler(repo *database.ModuleRepository, sessions authports.SessionValidator) *ModuleHandler {
	return &ModuleHandler{repo: repo, sessions: sessions}
}

func (h *ModuleHandler) RegisterRoutes(v1 *gin.RouterGroup) {
	group := v1.Group("/modules", authhttp.CompanyAuth(h.sessions, writeError))
	group.GET("", h.list(false, ownModuleCompany))
	group.GET("/library", h.list(true, ownModuleCompany))
	group.GET("/library/problems", h.problems)
	group.POST("", h.save(false, ownModuleCompany))
	group.GET("/:id", h.moduleAction("get", ownModuleCompany))
	group.PUT("/:id", h.save(true, ownModuleCompany))
	group.POST("/:id/publish", h.moduleAction("publish", ownModuleCompany))
	group.POST("/:id/copy", h.moduleAction("copy", ownModuleCompany))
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
	items, err := h.repo.Problems(c.Request.Context())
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
