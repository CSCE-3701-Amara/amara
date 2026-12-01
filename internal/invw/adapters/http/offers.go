package http

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	authhttp "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/http"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
	"github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

type OfferHandler struct {
	repo     *database.OfferRepository
	sessions ports.SessionValidator
}

func NewOfferHandler(repo *database.OfferRepository, sessions ports.SessionValidator) *OfferHandler {
	return &OfferHandler{repo: repo, sessions: sessions}
}

func (h *OfferHandler) RegisterRoutes(v1 *gin.RouterGroup) {
	auth := authhttp.AuthenticatedAuth(h.sessions)
	v1.GET("/offers", auth, h.list)
	v1.GET("/applications/:applicationId/offers", auth, h.listApplication)
	v1.POST("/applications/:applicationId/offers", auth, h.create)
	v1.GET("/offers/:offerId", auth, h.get)
	v1.POST("/offers/:offerId/response", auth, h.respond)
	v1.POST("/offers/:offerId/deadline-extensions", auth, h.extend)
	v1.POST("/offers/:offerId/withdrawal", auth, h.withdraw)
}

func (h *OfferHandler) list(c *gin.Context) {
	identity, ok := authhttp.Identity(c)
	if !ok || !offerAccount(identity.AccountType) {
		writeError(c, http.StatusForbidden, "forbidden", "Only candidates and hiring teams can view offers.")
		return
	}
	limit, offset, ok := offerPage(c)
	if !ok {
		return
	}
	status := strings.TrimSpace(c.Query("status"))
	switch status {
	case "", "pending", "accepted", "declined", "expired", "withdrawn":
	default:
		writeError(c, http.StatusBadRequest, "invalid_offer_status", "Choose a valid offer status.")
		return
	}
	applicationID := strings.TrimSpace(c.Query("applicationId"))
	if applicationID != "" && !validUUID(applicationID) {
		writeError(c, http.StatusBadRequest, "invalid_application_id", "A valid application ID is required.")
		return
	}
	data, err := h.repo.List(c.Request.Context(), string(identity.AccountType), identity.AccountID, offerCompanyID(identity), status, applicationID, limit, offset)
	if err != nil {
		offerError(c, err)
		return
	}
	c.Data(http.StatusOK, "application/json", data)
}

func (h *OfferHandler) listApplication(c *gin.Context) {
	identity, ok := authhttp.Identity(c)
	if !ok || !offerAccount(identity.AccountType) {
		writeError(c, http.StatusForbidden, "forbidden", "Only candidates and hiring teams can view offers.")
		return
	}
	applicationID := c.Param("applicationId")
	if !validUUID(applicationID) {
		writeError(c, http.StatusBadRequest, "invalid_application_id", "A valid application ID is required.")
		return
	}
	limit, offset, ok := offerPage(c)
	if !ok {
		return
	}
	data, err := h.repo.ListApplication(c.Request.Context(), string(identity.AccountType), identity.AccountID, offerCompanyID(identity), applicationID, limit, offset)
	if err != nil {
		offerError(c, err)
		return
	}
	c.Data(http.StatusOK, "application/json", data)
}

func (h *OfferHandler) get(c *gin.Context) {
	identity, ok := authhttp.Identity(c)
	if !ok || !offerAccount(identity.AccountType) {
		writeError(c, http.StatusForbidden, "forbidden", "Only candidates and hiring teams can view offers.")
		return
	}
	if !validUUID(c.Param("offerId")) {
		writeError(c, http.StatusBadRequest, "invalid_offer_id", "A valid offer ID is required.")
		return
	}
	data, err := h.repo.Get(c.Request.Context(), c.Param("offerId"), string(identity.AccountType), identity.AccountID, offerCompanyID(identity))
	if err != nil {
		offerError(c, err)
		return
	}
	c.Data(http.StatusOK, "application/json", data)
}

func (h *OfferHandler) create(c *gin.Context) {
	identity, ok := authhttp.Identity(c)
	if !ok || identity.AccountType != domain.AccountTypeCompany {
		writeError(c, http.StatusForbidden, "forbidden", "Only the hiring company can create an offer.")
		return
	}
	applicationID := c.Param("applicationId")
	if !validUUID(applicationID) {
		writeError(c, http.StatusBadRequest, "invalid_application_id", "A valid application ID is required.")
		return
	}
	var body struct {
		CompensationSummary     string  `json:"compensationSummary"`
		ProposedStartDate       string  `json:"proposedStartDate"`
		ResponseDeadline        string  `json:"responseDeadline"`
		Message                 *string `json:"message"`
		ConfirmCapacityExceeded bool    `json:"confirmCapacityExceeded"`
	}
	if !decodeOfferBody(c, &body) {
		return
	}
	startDate, err := time.Parse("2006-01-02", body.ProposedStartDate)
	if err != nil {
		writeError(c, http.StatusUnprocessableEntity, "invalid_start_date", "Enter the proposed start date as YYYY-MM-DD.")
		return
	}
	deadline, err := time.Parse(time.RFC3339, body.ResponseDeadline)
	if err != nil {
		writeError(c, http.StatusUnprocessableEntity, "invalid_response_deadline", "Enter a valid response deadline.")
		return
	}
	message := ""
	if body.Message != nil {
		message = *body.Message
	}
	data, err := h.repo.Create(c.Request.Context(), database.OfferCreate{
		ApplicationID: applicationID, CompanyID: offerCompanyID(identity),
		CompensationSummary: body.CompensationSummary, ProposedStartDate: startDate,
		ResponseDeadline: deadline, Message: message,
		ConfirmCapacityExceeded: body.ConfirmCapacityExceeded,
	})
	if err != nil {
		offerError(c, err)
		return
	}
	c.Header("Location", "/v1/offers/"+jsonID(data))
	c.Data(http.StatusCreated, "application/json", data)
}

func (h *OfferHandler) respond(c *gin.Context) {
	identity, ok := authhttp.Identity(c)
	if !ok || identity.AccountType != domain.AccountTypeCandidate {
		writeError(c, http.StatusForbidden, "forbidden", "Only the candidate can respond to an offer.")
		return
	}
	if !validUUID(c.Param("offerId")) {
		writeError(c, http.StatusBadRequest, "invalid_offer_id", "A valid offer ID is required.")
		return
	}
	var body struct {
		Response string `json:"response"`
	}
	if !decodeOfferBody(c, &body) {
		return
	}
	data, err := h.repo.Respond(c.Request.Context(), c.Param("offerId"), identity.AccountID, body.Response)
	if err != nil {
		offerError(c, err)
		return
	}
	c.Data(http.StatusOK, "application/json", data)
}

func (h *OfferHandler) extend(c *gin.Context) {
	identity, ok := authhttp.Identity(c)
	if !ok || identity.AccountType != domain.AccountTypeCompany {
		writeError(c, http.StatusForbidden, "forbidden", "Only the hiring company can extend an offer deadline.")
		return
	}
	if !validUUID(c.Param("offerId")) {
		writeError(c, http.StatusBadRequest, "invalid_offer_id", "A valid offer ID is required.")
		return
	}
	var body struct {
		ResponseDeadline string `json:"responseDeadline"`
		Reason           string `json:"reason"`
	}
	if !decodeOfferBody(c, &body) {
		return
	}
	deadline, err := time.Parse(time.RFC3339, body.ResponseDeadline)
	if err != nil {
		writeError(c, http.StatusUnprocessableEntity, "invalid_response_deadline", "Enter a valid response deadline.")
		return
	}
	data, err := h.repo.Extend(c.Request.Context(), database.OfferDeadlineExtension{
		OfferID: c.Param("offerId"), CompanyID: offerCompanyID(identity), ActorID: identity.AccountID,
		ResponseDeadline: deadline, Reason: body.Reason,
	})
	if err != nil {
		offerError(c, err)
		return
	}
	c.Data(http.StatusOK, "application/json", data)
}

func (h *OfferHandler) withdraw(c *gin.Context) {
	identity, ok := authhttp.Identity(c)
	if !ok || identity.AccountType != domain.AccountTypeCompany {
		writeError(c, http.StatusForbidden, "forbidden", "Only the hiring company can withdraw an offer.")
		return
	}
	if !validUUID(c.Param("offerId")) {
		writeError(c, http.StatusBadRequest, "invalid_offer_id", "A valid offer ID is required.")
		return
	}
	data, err := h.repo.Withdraw(c.Request.Context(), c.Param("offerId"), offerCompanyID(identity))
	if err != nil {
		offerError(c, err)
		return
	}
	c.Data(http.StatusOK, "application/json", data)
}

func offerPage(c *gin.Context) (int, int, bool) {
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if err != nil || limit < 1 || limit > 100 {
		writeError(c, http.StatusBadRequest, "invalid_limit", "Limit must be between 1 and 100.")
		return 0, 0, false
	}
	offset, err := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if err != nil || offset < 0 {
		writeError(c, http.StatusBadRequest, "invalid_offset", "Offset must be zero or greater.")
		return 0, 0, false
	}
	return limit, offset, true
}

func decodeOfferBody(c *gin.Context, target any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_offer_request", "Offer details are invalid or incomplete.")
		return false
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		writeError(c, http.StatusBadRequest, "invalid_offer_request", "Send one JSON object for the offer request.")
		return false
	}
	return true
}

func offerAccount(accountType domain.AccountType) bool {
	return accountType == domain.AccountTypeCandidate || accountType == domain.AccountTypeCompany
}

func offerCompanyID(identity ports.Identity) string {
	if identity.AccountType == domain.AccountTypeCompany {
		return identity.AccountID
	}
	return identity.CompanyID
}

func validUUID(value string) bool {
	var id pgtype.UUID
	return id.Scan(value) == nil && id.Valid
}

func jsonID(data []byte) string {
	var record struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(data, &record) != nil {
		return ""
	}
	return record.ID
}

func offerError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, database.ErrOfferNotFound):
		writeError(c, http.StatusNotFound, "offer_not_found", "This offer is not available.")
	case errors.Is(err, database.ErrOfferCapacityExceeded):
		writeError(c, http.StatusConflict, "offer_capacity_exceeded", "Pending and accepted offers exceed the posting’s open positions. Confirm the capacity warning before sending.")
	case errors.Is(err, database.ErrOfferCapacityUnavailable):
		writeError(c, http.StatusServiceUnavailable, "offer_capacity_unavailable", "Posting capacity could not be verified. The offer was not sent.")
	case errors.Is(err, database.ErrOfferExpired):
		writeError(c, http.StatusConflict, "offer_expired", "The offer deadline has passed and the offer is now expired.")
	case errors.Is(err, database.ErrOfferConflict):
		writeError(c, http.StatusConflict, "offer_conflict", "The offer has changed or is no longer pending.")
	case errors.Is(err, database.ErrOfferInvalid):
		writeError(c, http.StatusUnprocessableEntity, "invalid_offer", "Check the offer details and deadline, then try again.")
	default:
		writeError(c, http.StatusInternalServerError, "offer_unavailable", "The offer could not be loaded or updated.")
	}
}
