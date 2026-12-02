package http

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	authdomain "github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	authports "github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
	"github.com/CSCE-3701-Amara/amara/internal/invw/domain"
)

type OfferHandler struct {
	repo     *database.OfferRepository
	sessions authports.SessionValidator
}

func NewOfferHandler(repo *database.OfferRepository, sessions authports.SessionValidator) *OfferHandler {
	return &OfferHandler{repo: repo, sessions: sessions}
}

func (h *OfferHandler) RegisterRoutes(v1 *gin.RouterGroup) {
	actor := authhttp.AuthenticatedAuth(h.sessions)
	candidate := authhttp.CandidateAuthWithErrorWriter(h.sessions, writeError)
	company := authhttp.CompanyAuth(h.sessions, writeError)
	v1.GET("/offers", actor, h.list)
	v1.GET("/offers/:offerId", actor, h.get)
	v1.POST("/offers/:offerId/response", candidate, h.respond)
	v1.POST("/offers/:offerId/deadline-extensions", company, h.extendDeadline)
	v1.POST("/offers/:offerId/withdrawal", company, h.withdraw)
	v1.GET("/applications/:application_id/offers", actor, h.list)
	v1.POST("/applications/:application_id/offers", company, h.create)
	v1.GET("/applications/:application_id/scorecard", company, h.getApplicationScorecard)
	v1.GET("/jobs/:id/finalists", company, h.listFinalists)
	v1.POST("/applications/:application_id/rejection", company, h.rejectFinalist)
	v1.POST("/jobs/:id/finalist-rejections", company, h.rejectJobFinalists)
}

func offerViewer(c *gin.Context) (domain.OfferViewer, bool) {
	identity, _ := authhttp.Identity(c)
	switch identity.AccountType {
	case authdomain.AccountTypeCandidate:
		if identity.AccountID != "" {
			return domain.OfferViewer{CandidateID: identity.AccountID}, true
		}
	case authdomain.AccountTypeCompany:
		if identity.CompanyID != "" {
			return domain.OfferViewer{CompanyID: identity.CompanyID}, true
		}
	}
	writeError(c, http.StatusForbidden, "forbidden", "This account cannot access offers.")
	return domain.OfferViewer{}, false
}

func (h *OfferHandler) list(c *gin.Context) {
	viewer, ok := offerViewer(c)
	if !ok {
		return
	}
	query := domain.OfferQuery{ApplicationID: c.Param("application_id"), Status: c.Query("status")}
	if query.ApplicationID == "" {
		query.ApplicationID = c.Query("applicationId")
	}
	if query.ApplicationID != "" {
		ids := []string{query.ApplicationID}
		if !normalizeIDs(ids) {
			writeError(c, http.StatusBadRequest, "invalid_application_id", "Application ID must be a UUID.")
			return
		}
		query.ApplicationID = ids[0]
	}
	query.Limit, query.Offset, ok = offerPageBounds(c)
	if !ok {
		return
	}
	switch query.Status {
	case "", "pending", "accepted", "declined", "expired", "withdrawn":
	default:
		writeError(c, http.StatusBadRequest, "invalid_offer_status", "Unknown offer status.")
		return
	}
	items, total, err := h.repo.List(c.Request.Context(), viewer, query)
	writeOfferResult(c, http.StatusOK, gin.H{
		"data": items, "pagination": gin.H{"limit": query.Limit, "offset": query.Offset, "total": total},
	}, err)
}

func (h *OfferHandler) listFinalists(c *gin.Context) {
	viewer, ok := offerViewer(c)
	if !ok {
		return
	}
	postingID, ok := offerResourceID(c, "id")
	if !ok {
		return
	}
	limit, offset, ok := offerPageBounds(c)
	if !ok {
		return
	}
	stageID := c.Query("stageId")
	if stageID != "" {
		ids := []string{stageID}
		if !normalizeIDs(ids) {
			writeError(c, http.StatusBadRequest, "invalid_stage_id", "Stage ID must be a UUID.")
			return
		}
		stageID = ids[0]
	}
	page, err := h.repo.ListFinalists(c.Request.Context(), viewer.CompanyID, postingID, limit, offset, c.Query("rejected") == "true", stageID)
	if errors.Is(err, domain.ErrOfferNotFound) {
		writeError(c, http.StatusNotFound, "posting_not_found", "The job posting was not found.")
		return
	}
	if err == nil {
		var response struct {
			Data []struct {
				ApplicationID string          `json:"applicationId"`
				Identity      json.RawMessage `json:"identity"`
			} `json:"data"`
		}
		if json.Unmarshal(page, &response) == nil {
			var masked []string
			for _, item := range response.Data {
				if item.ApplicationID != "" && len(item.Identity) == 0 {
					masked = append(masked, item.ApplicationID)
				}
			}
			if auditErr := h.repo.AuditMaskedFinalistAccess(c.Request.Context(), viewer.CompanyID, postingID, masked); auditErr != nil {
				err = auditErr
			}
		}
	}
	writeOfferResult(c, http.StatusOK, page, err)
}

func (h *OfferHandler) getApplicationScorecard(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	ids := []string{c.Param("application_id")}
	if !normalizeIDs(ids) {
		writeError(c, http.StatusBadRequest, "invalid_application_id", "The application ID must be a UUID.")
		return
	}
	identity, _ := authhttp.Identity(c)
	scorecard, err := h.repo.GetApplicationScorecard(c.Request.Context(), identity.CompanyID, ids[0])
	switch {
	case err == nil:
		c.Data(http.StatusOK, "application/json", scorecard)
	case errors.Is(err, domain.ErrOfferNotFound):
		writeError(c, http.StatusNotFound, "application_not_found", "The application was not found.")
	default:
		writeOfferResult(c, http.StatusOK, nil, err)
	}
}

func offerPageBounds(c *gin.Context) (int, int, bool) {
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if err != nil || limit < 1 || limit > 100 {
		writeError(c, http.StatusBadRequest, "invalid_limit", "Limit must be between 1 and 100.")
		return 0, 0, false
	}
	offset, err := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if err != nil || offset < 0 {
		writeError(c, http.StatusBadRequest, "invalid_offset", "Offset must be a nonnegative integer.")
		return 0, 0, false
	}
	return limit, offset, true
}

func (h *OfferHandler) get(c *gin.Context) {
	viewer, ok := offerViewer(c)
	if !ok {
		return
	}
	id, ok := offerResourceID(c, "offerId")
	if !ok {
		return
	}
	offer, err := h.repo.Get(c.Request.Context(), viewer, id)
	writeOfferResult(c, http.StatusOK, offer, err)
}

func (h *OfferHandler) respond(c *gin.Context) {
	id, ok := offerResourceID(c, "offerId")
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	var request struct {
		Response string `json:"response"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_offer_response", "An offer response is required.")
		return
	}
	if request.Response != "accepted" && request.Response != "declined" {
		writeError(c, http.StatusUnprocessableEntity, "invalid_offer_response", "Response must be accepted or declined.")
		return
	}
	identity, _ := authhttp.Identity(c)
	offer, err := h.repo.Respond(c.Request.Context(), identity.AccountID, id, request.Response)
	writeOfferResult(c, http.StatusOK, offer, err)
}

func (h *OfferHandler) create(c *gin.Context) {
	viewer, ok := offerViewer(c)
	if !ok {
		return
	}
	id, ok := offerResourceID(c, "application_id")
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	var request domain.OfferCreate
	if err := c.ShouldBindJSON(&request); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_offer", "An offer request is required.")
		return
	}
	request.CompensationSummary = strings.TrimSpace(request.CompensationSummary)
	date, dateErr := time.Parse(time.DateOnly, request.ProposedStartDate)
	if request.CompensationSummary == "" || dateErr != nil || date.Year() < 1 || request.ResponseDeadline.IsZero() {
		writeError(c, http.StatusUnprocessableEntity, "invalid_offer", "A compensation summary, proposed start date, and response deadline are required.")
		return
	}
	offer, err := h.repo.Create(c.Request.Context(), viewer.CompanyID, id, request)
	if err == nil {
		c.Header("Location", "/v1/offers/"+offer.ID)
	}
	writeOfferResult(c, http.StatusCreated, offer, err)
}

func (h *OfferHandler) extendDeadline(c *gin.Context) {
	id, ok := offerResourceID(c, "offerId")
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	var request domain.OfferDeadlineExtension
	if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.Reason) == "" || len(request.Reason) > 2000 || request.ResponseDeadline.IsZero() {
		writeError(c, http.StatusBadRequest, "invalid_offer_extension", "Provide a later response deadline and a reason of at most 2,000 characters.")
		return
	}
	identity, _ := authhttp.Identity(c)
	offer, err := h.repo.ExtendDeadline(c.Request.Context(), identity.CompanyID, identity.AccountID, id, request)
	writeOfferResult(c, http.StatusOK, offer, err)
}

func (h *OfferHandler) withdraw(c *gin.Context) {
	id, ok := offerResourceID(c, "offerId")
	if !ok {
		return
	}
	identity, _ := authhttp.Identity(c)
	offer, err := h.repo.Withdraw(c.Request.Context(), identity.CompanyID, id)
	writeOfferResult(c, http.StatusOK, offer, err)
}

func offerResourceID(c *gin.Context, param string) (string, bool) {
	ids := []string{c.Param(param)}
	if !normalizeIDs(ids) {
		writeError(c, http.StatusBadRequest, "invalid_resource_id", "The resource ID must be a UUID.")
		return "", false
	}
	return ids[0], true
}

func writeOfferResult(c *gin.Context, status int, result any, err error) {
	c.Header("Cache-Control", "no-store")
	var existing *domain.ExistingOfferError
	switch {
	case err == nil:
		c.JSON(status, result)
	case errors.As(err, &existing):
		c.Header("Content-Type", "application/problem+json")
		c.JSON(http.StatusConflict, gin.H{
			"type": "about:blank", "title": "Conflict", "status": http.StatusConflict,
			"instance": c.Request.URL.Path, "code": "offer_conflict", "detail": err.Error(),
			"existingOffer": gin.H{"id": existing.ID, "status": existing.Status},
		})
	case errors.Is(err, domain.ErrOfferNotFound):
		writeError(c, http.StatusNotFound, "offer_not_found", err.Error())
	case errors.Is(err, domain.ErrOfferExpired):
		writeError(c, http.StatusConflict, "offer_expired", err.Error())
	case errors.Is(err, domain.ErrOfferConflict):
		writeError(c, http.StatusConflict, "offer_conflict", err.Error())
	case errors.Is(err, domain.ErrOfferCapacityExceeded):
		writeError(c, http.StatusConflict, "offer_capacity_exceeded", err.Error())
	case errors.Is(err, domain.ErrOfferCapacityUnavailable):
		var capacity *domain.OfferCapacityUnavailableError
		if errors.As(err, &capacity) {
			c.JSON(http.StatusServiceUnavailable, gin.H{"code": "offer_capacity_unavailable", "detail": capacity.Error(), "postingId": capacity.PostingID})
		} else {
			writeError(c, http.StatusServiceUnavailable, "offer_capacity_unavailable", "Set the number of open positions on the job posting before sending an offer.")
		}
	case errors.Is(err, domain.ErrOfferDeadlineInvalid):
		writeError(c, http.StatusUnprocessableEntity, "invalid_offer_deadline", err.Error())
	default:
		slog.ErrorContext(c.Request.Context(), "offer request failed", "error", err)
		writeError(c, http.StatusInternalServerError, "offer_unavailable", "The offer request could not be completed.")
	}
}
