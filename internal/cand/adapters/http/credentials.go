package http

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/CSCE-3701-Amara/amara/internal/cand/domain"
)

type CredentialReader interface {
	List(context.Context, string) ([]domain.Credential, error)
}

type CredentialHandler struct {
	reader   CredentialReader
	sessions ports.SessionValidator
}

func NewCredentialHandler(reader CredentialReader, sessions ports.SessionValidator) *CredentialHandler {
	return &CredentialHandler{reader: reader, sessions: sessions}
}

func (h *CredentialHandler) RegisterRoutes(group *gin.RouterGroup) {
	candidateAuth := authhttp.CandidateAuthWithErrorWriter(h.sessions, writeTrackingError)
	group.GET("/candidates/me/credentials", candidateAuth, h.list)
}

func (h *CredentialHandler) list(c *gin.Context) {
	identity, _ := authhttp.Identity(c)
	credentials, err := h.reader.List(c.Request.Context(), identity.AccountID)
	if err != nil {
		writeTrackingError(c, http.StatusInternalServerError, "credentials_unavailable", "Your credentials could not be loaded.")
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": credentials})
}
