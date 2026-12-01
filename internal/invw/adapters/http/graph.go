package http

import (
	"encoding/json"
	"errors"
	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	"github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
	"github.com/gin-gonic/gin"
	"io"
	"net/http"
)

func (h *PipelineHandler) graph(save bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := pipelineID(c, "versionId")
		if !ok {
			return
		}
		identity, _ := authhttp.Identity(c)

		if save {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
			raw, err := io.ReadAll(c.Request.Body)
			var envelope struct {
				Revision int64 `json:"revision"`
			}
			if err != nil || json.Unmarshal(raw, &envelope) != nil {
				writeError(c, 400, "invalid_graph", "A valid graph is required.")
				return
			}
			result, err := h.repo.SaveGraphDraft(c.Request.Context(), identity.CompanyID, id, raw, envelope.Revision)
			if errors.Is(err, database.ErrGraphConflict) {
				writeError(c, 409, "graph_conflict", err.Error())
				return
			}
			if err != nil {
				writePipelineResult(c, 200, nil, err)
				return
			}
			c.Data(200, "application/json", result)
			return
		}
		draft, err := h.repo.GraphDraft(c.Request.Context(), identity.CompanyID, id)
		if err != nil {
			writePipelineResult(c, 200, nil, err)
			return
		}
		if draft != nil {
			c.Data(200, "application/json", draft)
			return
		}
		graph, err := h.repo.Graph(c.Request.Context(), identity.CompanyID, id)
		writePipelineResult(c, 200, graph, err)

	}
}

func (h *PipelineHandler) validateGraph(c *gin.Context) {
	id, ok := pipelineID(c, "versionId")
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
	raw, err := io.ReadAll(c.Request.Body)
	if err != nil || !json.Valid(raw) {
		writeError(c, 400, "invalid_graph", "A valid graph is required.")
		return
	}
	identity, _ := authhttp.Identity(c)
	issues, err := h.repo.ValidateGraphDraft(c.Request.Context(), identity.CompanyID, id, raw)
	if err != nil {
		writePipelineResult(c, 200, nil, err)
		return
	}
	c.JSON(200, gin.H{"valid": len(issues) == 0, "issues": issues})
}
