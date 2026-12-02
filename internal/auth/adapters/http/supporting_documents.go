package http

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/CSCE-3701-Amara/amara/internal/auth/application"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/gin-gonic/gin"
)

type SupportingDocumentHandler struct {
	service   *application.SupportingDocuments
	validator ports.SessionValidator
}

func NewSupportingDocumentHandler(service *application.SupportingDocuments, validator ports.SessionValidator) (*SupportingDocumentHandler, error) {
	if service == nil || validator == nil {
		return nil, errors.New("supporting document dependencies must not be nil")
	}
	return &SupportingDocumentHandler{service: service, validator: validator}, nil
}

func (h *SupportingDocumentHandler) RegisterRoutes(group *gin.RouterGroup) {
	routes := group.Group("/auth/documents", AuthenticatedAuth(h.validator))
	routes.GET("", h.list)
	routes.POST("", h.upload)
	routes.GET("/:documentId", h.download)
	routes.DELETE("/:documentId", h.delete)
	routes.POST("/:documentId/extract", h.extract)
	routes.PATCH("/:documentId", h.visibility)
	group.GET("/candidates/:candidateId/documents", h.candidateDocuments)
	group.GET("/candidates/:candidateId/documents/:documentId", h.candidateDownload)
	group.GET("/candidates/shared/:token/documents", h.candidateDocuments)
	group.GET("/candidates/shared/:token/documents/:documentId", h.candidateDownload)
	group.GET("/companies/:companyId/documents", h.companyDocuments)
	group.GET("/companies/:companyId/documents/:documentId", h.companyDownload)
}

func (h *SupportingDocumentHandler) list(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	identity, ok := Identity(c)
	if !ok {
		authenticationRequired(c)
		return
	}
	documents, err := h.service.List(c.Request.Context(), identity.AccountID, identity.AccountType)
	if err != nil {
		writeSupportingDocumentError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": documents})
}

func (h *SupportingDocumentHandler) upload(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	identity, ok := Identity(c)
	if !ok {
		authenticationRequired(c)
		return
	}
	if identity.AccountType != domain.AccountTypeCandidate && identity.AccountType != domain.AccountTypeCompany && identity.AccountType != domain.AccountTypeInterviewer {
		writeProblem(c.Writer, http.StatusForbidden, "document_upload_forbidden", "This account cannot upload supporting documents.")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, domain.MaxSupportingDocumentBytes+(1<<20))
	if err := c.Request.ParseMultipartForm(1 << 20); err != nil {
		if c.Request.MultipartForm != nil {
			_ = c.Request.MultipartForm.RemoveAll()
		}
		if strings.Contains(strings.ToLower(err.Error()), "request body too large") {
			writeProblem(c.Writer, http.StatusRequestEntityTooLarge, "document_too_large", "Supporting documents must be 10 MB or smaller.")
			return
		}
		writeProblem(c.Writer, http.StatusBadRequest, "invalid_document_upload", "Upload one PDF or DOCX file using the document field.")
		return
	}
	if c.Request.MultipartForm != nil {
		defer c.Request.MultipartForm.RemoveAll()
	} else {
		writeProblem(c.Writer, http.StatusBadRequest, "invalid_document_upload", "Upload one PDF or DOCX file using the document field.")
		return
	}
	files := c.Request.MultipartForm.File["document"]
	if len(files) != 1 || len(c.Request.MultipartForm.File) != 1 || (len(c.Request.MultipartForm.Value) > 1 || (len(c.Request.MultipartForm.Value) == 1 && len(c.Request.MultipartForm.Value["visibility"]) != 1)) {
		writeProblem(c.Writer, http.StatusUnprocessableEntity, "invalid_document_upload", "Upload exactly one PDF or DOCX file using the document field.")
		return
	}
	file, err := files[0].Open()
	if err != nil {
		writeProblem(c.Writer, http.StatusBadRequest, "invalid_document_upload", "The selected file could not be read.")
		return
	}
	content, err := io.ReadAll(io.LimitReader(file, domain.MaxSupportingDocumentBytes+1))
	_ = file.Close()
	if err != nil {
		writeProblem(c.Writer, http.StatusBadRequest, "invalid_document_upload", "The selected file could not be read.")
		return
	}
	if len(content) > domain.MaxSupportingDocumentBytes {
		writeProblem(c.Writer, http.StatusRequestEntityTooLarge, "document_too_large", "Supporting documents must be 10 MB or smaller.")
		return
	}
	document, err := h.service.Upload(c.Request.Context(), identity.AccountID, identity.AccountType, filepath.Base(files[0].Filename), content, c.DefaultPostForm("visibility", domain.DocumentPrivate))
	if err != nil {
		writeSupportingDocumentError(c, err)
		return
	}
	c.JSON(http.StatusCreated, document)
}

func (h *SupportingDocumentHandler) download(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	identity, ok := Identity(c)
	if !ok {
		authenticationRequired(c)
		return
	}
	document, err := h.service.Get(c.Request.Context(), identity.AccountID, identity.AccountType, c.Param("documentId"))
	if err != nil {
		writeSupportingDocumentError(c, err)
		return
	}
	writeDocumentDownload(c, document)
}

func writeDocumentDownload(c *gin.Context, document domain.SupportingDocumentContent) {
	filename := mime.FormatMediaType("attachment", map[string]string{"filename": document.Filename})
	if filename == "" {
		filename = "attachment"
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Disposition", filename)
	c.Data(http.StatusOK, document.MediaType, document.Content)
}

func (h *SupportingDocumentHandler) delete(c *gin.Context) {
	identity, ok := Identity(c)
	if !ok {
		authenticationRequired(c)
		return
	}
	if err := h.service.Delete(c.Request.Context(), identity.AccountID, identity.AccountType, c.Param("documentId")); err != nil {
		writeSupportingDocumentError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *SupportingDocumentHandler) extract(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	identity, ok := Identity(c)
	if !ok {
		authenticationRequired(c)
		return
	}
	if identity.AccountType != domain.AccountTypeCandidate {
		writeProblem(c.Writer, http.StatusForbidden, "profile_extraction_forbidden", "Only candidates can review profile suggestions from a document.")
		return
	}
	suggestions, err := h.service.ExtractProfileSuggestions(c.Request.Context(), identity.AccountID, identity.AccountType, c.Param("documentId"))
	if err != nil {
		writeSupportingDocumentError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"suggestions": suggestions, "requiresReview": true})
}

func writeSupportingDocumentError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidDocumentVisibility):
		writeProblem(c.Writer, http.StatusUnprocessableEntity, "invalid_document_visibility", "Only company accounts can change document privacy. Candidate documents are always public.")
	case errors.Is(err, domain.ErrInvalidSupportingDocument):
		writeProblem(c.Writer, http.StatusUnprocessableEntity, "invalid_supporting_document", "Upload a valid PDF or DOCX file no larger than 10 MB.")
	case errors.Is(err, domain.ErrDocumentExtractionUnavailable):
		writeProblem(c.Writer, http.StatusServiceUnavailable, "document_extraction_unavailable", "Scanned PDF extraction is currently unavailable. Try a PDF with selectable text or a DOCX file.")
	case errors.Is(err, domain.ErrSupportingDocumentNotFound):
		writeProblem(c.Writer, http.StatusNotFound, "supporting_document_not_found", "The supporting document was not found.")
	default:
		writeProblem(c.Writer, http.StatusInternalServerError, "supporting_documents_unavailable", "The supporting document request could not be completed.")
	}
}

func (h *SupportingDocumentHandler) visibility(c *gin.Context) {
	identity, _ := Identity(c)
	var body struct {
		Visibility string `json:"visibility"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
	if c.ShouldBindJSON(&body) != nil {
		writeSupportingDocumentError(c, domain.ErrInvalidSupportingDocument)
		return
	}
	document, err := h.service.SetVisibility(c.Request.Context(), identity.AccountID, identity.AccountType, c.Param("documentId"), body.Visibility)
	if err != nil {
		writeSupportingDocumentError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, document)
}

// Anonymous viewers only see public files. Invalid sessions never grant access.
func (h *SupportingDocumentHandler) documentViewer(c *gin.Context) ports.Identity {
	cookie, err := c.Request.Cookie(sessionCookieName)
	if err != nil {
		return ports.Identity{}
	}
	identity, err := h.validator.ValidateSession(c.Request.Context(), cookie.Value)
	if err != nil {
		return ports.Identity{}
	}
	return identity
}

func (h *SupportingDocumentHandler) companyDocuments(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	viewer := h.documentViewer(c)
	documents, err := h.service.CompanyDocuments(c.Request.Context(), c.Param("companyId"), viewer.AccountID, viewer.AccountType)
	if err != nil {
		writeSupportingDocumentError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": documents})
}

func (h *SupportingDocumentHandler) companyDownload(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	viewer := h.documentViewer(c)
	document, err := h.service.CompanyDocument(c.Request.Context(), c.Param("companyId"), c.Param("documentId"), viewer.AccountID, viewer.AccountType)
	if err != nil {
		writeSupportingDocumentError(c, err)
		return
	}
	writeDocumentDownload(c, document)
}

func (h *SupportingDocumentHandler) candidateDocuments(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	documents, err := h.service.CandidateDocuments(c.Request.Context(), c.Param("candidateId"), c.Param("token"))
	if err != nil {
		writeSupportingDocumentError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": documents})
}

func (h *SupportingDocumentHandler) candidateDownload(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	document, err := h.service.CandidateDocument(c.Request.Context(), c.Param("candidateId"), c.Param("token"), c.Param("documentId"))
	if err != nil {
		writeSupportingDocumentError(c, err)
		return
	}
	writeDocumentDownload(c, document)
}
