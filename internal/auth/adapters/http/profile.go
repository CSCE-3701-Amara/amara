package http

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/CSCE-3701-Amara/amara/internal/auth/application"
	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
)

type ProfileHandler struct {
	service   *application.ProfileService
	validator ports.SessionValidator
}

func NewProfileHandler(service *application.ProfileService, validator ports.SessionValidator) (*ProfileHandler, error) {
	if service == nil {
		return nil, errors.New("profile service must not be nil")
	}
	if validator == nil {
		return nil, errors.New("session validator must not be nil")
	}
	return &ProfileHandler{service: service, validator: validator}, nil
}

func (h *ProfileHandler) RegisterRoutes(group *gin.RouterGroup) {
	group.GET("/companies/me", CompanyAuth(h.validator, writeSessionError), h.getOwnCompany)
	group.GET("/candidates/me", CandidateAuth(h.validator), h.getOwnCandidate)
	group.POST("/candidates/me/share", CandidateAuth(h.validator), h.createCandidateShare)
	group.DELETE("/candidates/me/share", CandidateAuth(h.validator), h.stopCandidateSharing)
	group.GET("/candidates/shared/:token", h.getSharedCandidate)
	group.PATCH("/candidates/me", CandidateAuth(h.validator), h.updateCandidate)
	group.PATCH("/companies/me", CompanyAuth(h.validator, writeSessionError), h.updateCompany)
	group.GET("/companies/me/interviewers", CompanyAuth(h.validator, writeSessionError), h.listCompanyInterviewers)
	group.GET("/companies/me/applications/:applicationId/candidate-profile", CompanyAuth(h.validator, writeSessionError), h.getCompanyCandidateProfile)
	group.GET("/companies/:companyId", h.getPublicCompany)
	group.GET("/interviewers/me", AuthenticatedAuth(h.validator), h.getOwnInterviewer)
	group.PATCH("/interviewers/me", AuthenticatedAuth(h.validator), h.updateInterviewer)
}

type candidateProfileRequest struct {
	Name              *string `json:"name"`
	PhoneNumber       *string `json:"phoneNumber"`
	GithubProfile     *string `json:"githubProfile"`
	LinkedinProfile   *string `json:"linkedinProfile"`
	PortfolioLink     *string `json:"portfolioLink"`
	Gender            *string `json:"gender"`
	BirthDate         *string `json:"birthDate"`
	Nationality       *string `json:"nationality"`
	Address           *string `json:"address"`
	Biography         *string `json:"biography"`
	YearsOfExperience *int32  `json:"yearsOfExperience"`
	Available         *bool   `json:"available"`
}

type optionalString struct {
	Value   string
	Present bool
	Null    bool
}

func (o *optionalString) UnmarshalJSON(data []byte) error {
	o.Present = true
	if string(data) == "null" {
		o.Null = true
		return nil
	}
	return json.Unmarshal(data, &o.Value)
}

type companyProfileRequest struct {
	LegalName       optionalString `json:"legalName"`
	DisplayName     optionalString `json:"displayName"`
	Description     optionalString `json:"description"`
	WebsiteLink     optionalString `json:"websiteLink"`
	LogoURL         optionalString `json:"logoUrl"`
	ContactPhone    optionalString `json:"contactPhone"`
	ContactEmail    optionalString `json:"contactEmail"`
	LinkedinProfile optionalString `json:"linkedinProfile"`
}

type interviewerProfileRequest struct {
	Name string `json:"name"`
}

func decodeProfileRequest(w http.ResponseWriter, r *http.Request, input any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil || bytes.Equal(raw, []byte("null")) {
		writeProblem(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeProblem(w, http.StatusBadRequest, "invalid_json", "request body must contain exactly one JSON object")
		return false
	}
	payloadDecoder := json.NewDecoder(bytes.NewReader(raw))
	payloadDecoder.DisallowUnknownFields()
	if err := payloadDecoder.Decode(input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid_json", "request body must be valid JSON")
		return false
	}
	return true
}

func (h *ProfileHandler) updateCandidate(c *gin.Context) {
	identity, ok := Identity(c)
	if !ok {
		writeProblem(c.Writer, 500, "internal_error", "An internal server error occurred.")
		return
	}
	h.updateCandidateProfile(c, identity.AccountID)
}

func (h *ProfileHandler) updateCandidateProfile(c *gin.Context, accountID string) {
	var input candidateProfileRequest
	if !decodeProfileRequest(c.Writer, c.Request, &input) {
		return
	}
	var birth *time.Time
	if input.BirthDate != nil {
		value, err := time.Parse("2006-01-02", *input.BirthDate)
		if err != nil {
			writeProblem(c.Writer, 422, "invalid_profile", "birthDate must be a valid date")
			return
		}
		birth = &value
	}
	profile, err := h.service.UpdateCandidate(c.Request.Context(), accountID, domain.CandidateProfilePatch{
		Name: input.Name, PhoneNumber: input.PhoneNumber, GithubProfile: input.GithubProfile,
		LinkedinProfile: input.LinkedinProfile, PortfolioLink: input.PortfolioLink, Gender: input.Gender,
		BirthDate: birth, Nationality: input.Nationality, Address: input.Address, Biography: input.Biography,
		YearsOfExperience: input.YearsOfExperience, Available: input.Available,
	})
	if err != nil {
		writeProfileError(c.Writer, err)
		return
	}
	writeJSON(c.Writer, http.StatusOK, makeCandidateProfileResponse(profile))
}

func (h *ProfileHandler) getOwnCandidate(c *gin.Context) {
	identity, ok := Identity(c)
	if !ok {
		writeProblem(c.Writer, http.StatusInternalServerError, "internal_error", "An internal server error occurred.")
		return
	}
	h.getCandidate(c, identity.AccountID)
}

func (h *ProfileHandler) getCandidate(c *gin.Context, accountID string) {
	profile, err := h.service.GetCandidate(c.Request.Context(), accountID)
	if err != nil {
		writeProfileError(c.Writer, err)
		return
	}
	writeJSON(c.Writer, http.StatusOK, makeCandidateProfileResponse(profile))
}

func (h *ProfileHandler) getOwnCompany(c *gin.Context) {
	identity, ok := Identity(c)
	if !ok {
		writeProblem(c.Writer, http.StatusInternalServerError, "internal_error", "An internal server error occurred.")
		return
	}
	h.getCompany(c, identity.AccountID)
}

func (h *ProfileHandler) getCompany(c *gin.Context, accountID string) {
	profile, err := h.service.GetCompany(c.Request.Context(), accountID, true)
	if err != nil {
		writeProfileError(c.Writer, err)
		return
	}
	writeJSON(c.Writer, http.StatusOK, makeCompanyProfileResponse(profile))
}

func (h *ProfileHandler) getPublicCompany(c *gin.Context) {
	profile, err := h.service.GetPublicCompany(c.Request.Context(), c.Param("companyId"))
	if err != nil {
		writeProfileError(c.Writer, err)
		return
	}
	writeJSON(c.Writer, http.StatusOK, makeCompanyProfileResponse(profile))
}

func (h *ProfileHandler) getCompanyCandidateProfile(c *gin.Context) {
	identity, ok := Identity(c)
	if !ok {
		writeProblem(c.Writer, http.StatusInternalServerError, "internal_error", "An internal server error occurred.")
		return
	}
	profile, err := h.service.GetCandidateForCompanyApplication(c.Request.Context(), identity.AccountID, c.Param("applicationId"))
	if err != nil {
		writeProfileError(c.Writer, err)
		return
	}
	writeJSON(c.Writer, http.StatusOK, employerCandidateProfileResponse{
		AnonymousIdentifier: profile.AnonymousIdentifier, CandidateID: profile.CandidateID,
		Name: profile.Name, Biography: profile.Biography, YearsOfExperience: profile.YearsOfExperience,
		GithubProfile: profile.GithubProfile, LinkedinProfile: profile.LinkedinProfile,
		PortfolioLink: profile.PortfolioLink, Amarat: profile.Amarat, IdentityHidden: profile.IdentityHidden,
	})
}

func (h *ProfileHandler) getOwnInterviewer(c *gin.Context) {
	identity, ok := Identity(c)
	if !ok {
		writeProblem(c.Writer, http.StatusInternalServerError, "internal_error", "An internal server error occurred.")
		return
	}
	if identity.AccountType != domain.AccountTypeInterviewer {
		writeProblem(c.Writer, http.StatusForbidden, "forbidden", "This account cannot access the requested resource.")
		return
	}
	profile, err := h.service.GetInterviewer(c.Request.Context(), identity.AccountID)
	if err != nil {
		writeProfileError(c.Writer, err)
		return
	}
	writeJSON(c.Writer, http.StatusOK, makeInterviewerProfileResponse(profile))
}

func (h *ProfileHandler) listCompanyInterviewers(c *gin.Context) {
	identity, ok := Identity(c)
	if !ok {
		writeProblem(c.Writer, http.StatusInternalServerError, "internal_error", "An internal server error occurred.")
		return
	}
	limit, offset, err := profilePagination(c)
	if err != nil {
		writeProblem(c.Writer, http.StatusBadRequest, "invalid_pagination", "limit must be between 1 and 100 and offset must be non-negative")
		return
	}
	profiles, total, err := h.service.ListCompanyInterviewers(c.Request.Context(), identity.AccountID, limit, offset)
	if err != nil {
		writeProfileError(c.Writer, err)
		return
	}
	data := make([]interviewerProfileResponse, 0, len(profiles))
	for _, profile := range profiles {
		data = append(data, makeInterviewerProfileResponse(profile))
	}
	writeJSON(c.Writer, http.StatusOK, gin.H{
		"data":       data,
		"pagination": gin.H{"limit": limit, "offset": offset, "total": total},
	})
}

func profilePagination(c *gin.Context) (int32, int32, error) {
	limit, offset := int64(20), int64(0)
	var err error
	if value := c.Query("limit"); value != "" {
		limit, err = strconv.ParseInt(value, 10, 32)
		if err != nil {
			return 0, 0, err
		}
	}
	if value := c.Query("offset"); value != "" {
		offset, err = strconv.ParseInt(value, 10, 32)
		if err != nil {
			return 0, 0, err
		}
	}
	if limit < 1 || limit > 100 || offset < 0 {
		return 0, 0, errors.New("invalid pagination")
	}
	return int32(limit), int32(offset), nil
}

func (h *ProfileHandler) updateCompany(c *gin.Context) {
	identity, ok := Identity(c)
	if !ok {
		writeProblem(c.Writer, 500, "internal_error", "An internal server error occurred.")
		return
	}
	h.updateCompanyProfile(c, identity.AccountID)
}

func (h *ProfileHandler) updateCompanyProfile(c *gin.Context, accountID string) {
	var input companyProfileRequest
	if !decodeProfileRequest(c.Writer, c.Request, &input) {
		return
	}
	patch := domain.CompanyProfilePatch{}
	set := func(o optionalString, value **string, clear *bool) {
		if !o.Present {
			return
		}
		if o.Null {
			*clear = true
		} else {
			v := o.Value
			*value = &v
		}
	}
	if input.LegalName.Present {
		if input.LegalName.Null {
			writeProblem(c.Writer, 422, "invalid_profile", "legalName cannot be null")
			return
		}
		v := input.LegalName.Value
		patch.LegalName = &v
	}
	set(input.DisplayName, &patch.DisplayName, &patch.ClearDisplayName)
	set(input.Description, &patch.Description, &patch.ClearDescription)
	set(input.WebsiteLink, &patch.WebsiteLink, &patch.ClearWebsiteLink)
	set(input.LogoURL, &patch.LogoURL, &patch.ClearLogoURL)
	set(input.ContactPhone, &patch.ContactPhone, &patch.ClearContactPhone)
	set(input.ContactEmail, &patch.ContactEmail, &patch.ClearContactEmail)
	set(input.LinkedinProfile, &patch.LinkedinProfile, &patch.ClearLinkedinProfile)
	profile, err := h.service.UpdateCompany(c.Request.Context(), accountID, patch)
	if err != nil {
		writeProfileError(c.Writer, err)
		return
	}
	writeJSON(c.Writer, http.StatusOK, companyProfileResponse{
		ID: profile.ID, LegalName: profile.LegalName, DisplayName: profile.DisplayName,
		Description: profile.Description, WebsiteLink: profile.WebsiteLink, LogoURL: profile.LogoURL,
		ContactPhone: profile.ContactPhone, ContactEmail: profile.ContactEmail,
		LinkedinProfile: profile.LinkedinProfile, Approved: profile.Approved,
	})
}

func (h *ProfileHandler) updateInterviewer(c *gin.Context) {
	identity, ok := Identity(c)
	if !ok {
		writeProblem(c.Writer, 500, "internal_error", "An internal server error occurred.")
		return
	}
	if identity.AccountType != domain.AccountTypeInterviewer {
		writeProblem(c.Writer, http.StatusForbidden, "forbidden", "This account cannot access the requested resource.")
		return
	}
	var input interviewerProfileRequest
	if !decodeProfileRequest(c.Writer, c.Request, &input) {
		return
	}
	profile, err := h.service.UpdateInterviewer(c.Request.Context(), identity.AccountID, input.Name)
	if err != nil {
		writeProfileError(c.Writer, err)
		return
	}
	writeJSON(c.Writer, http.StatusOK, interviewerProfileResponse{
		ID: profile.ID, CompanyID: profile.CompanyID, Name: profile.Name, Email: profile.Email,
		AccountStatus: profile.AccountStatus, CreatedAt: profile.CreatedAt, UpdatedAt: profile.UpdatedAt,
	})
}

func writeProfileError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidProfile):
		writeProblem(w, http.StatusUnprocessableEntity, "invalid_profile", "Profile information is invalid.")
	case errors.Is(err, domain.ErrProfileNotFound):
		writeProblem(w, http.StatusNotFound, "profile_not_found", "Profile was not found.")
	default:
		writeProblem(w, http.StatusInternalServerError, "internal_error", "An internal server error occurred.")
	}
}

type candidateProfileResponse struct {
	ID                string     `json:"id"`
	Name              string     `json:"name"`
	Email             string     `json:"email"`
	CreatedAt         time.Time  `json:"createdAt"`
	UpdatedAt         *time.Time `json:"updatedAt,omitempty"`
	PhoneNumber       string     `json:"phoneNumber,omitempty"`
	GithubProfile     string     `json:"githubProfile,omitempty"`
	LinkedinProfile   string     `json:"linkedinProfile,omitempty"`
	PortfolioLink     string     `json:"portfolioLink,omitempty"`
	Gender            string     `json:"gender,omitempty"`
	BirthDate         *string    `json:"birthDate,omitempty"`
	Nationality       string     `json:"nationality,omitempty"`
	Address           string     `json:"address,omitempty"`
	Biography         string     `json:"biography,omitempty"`
	YearsOfExperience *int       `json:"yearsOfExperience,omitempty"`
	Available         *bool      `json:"available,omitempty"`
	Amarat            []string   `json:"amarat,omitempty"`
}

func makeCandidateProfileResponse(p domain.CandidateProfile) candidateProfileResponse {
	var birthDate *string
	if p.BirthDate != nil {
		value := p.BirthDate.Format("2006-01-02")
		birthDate = &value
	}
	return candidateProfileResponse{ID: p.ID, Name: p.Name, Email: p.Email, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt, PhoneNumber: p.PhoneNumber, GithubProfile: p.GithubProfile, LinkedinProfile: p.LinkedinProfile, PortfolioLink: p.PortfolioLink, Gender: p.Gender, BirthDate: birthDate, Nationality: p.Nationality, Address: p.Address, Biography: p.Biography, YearsOfExperience: p.YearsOfExperience, Available: p.Available, Amarat: p.Amarat}
}

type companyProfileResponse struct {
	ID              string                         `json:"id"`
	LegalName       string                         `json:"legalName"`
	DisplayName     *string                        `json:"displayName"`
	Description     *string                        `json:"description"`
	WebsiteLink     *string                        `json:"websiteLink"`
	LogoURL         *string                        `json:"logoUrl"`
	ContactPhone    *string                        `json:"contactPhone"`
	ContactEmail    *string                        `json:"contactEmail"`
	LinkedinProfile *string                        `json:"linkedinProfile"`
	Approved        bool                           `json:"approved"`
	Postings        []publicCompanyPostingResponse `json:"postings,omitempty"`
}

type publicCompanyPostingResponse struct {
	ID             string    `json:"id"`
	Title          string    `json:"title"`
	Description    *string   `json:"description,omitempty"`
	Location       *string   `json:"location,omitempty"`
	SeniorityLevel *string   `json:"seniorityLevel,omitempty"`
	EmploymentType *string   `json:"employmentType,omitempty"`
	PublishedAt    time.Time `json:"publishedAt"`
}

type interviewerProfileResponse struct {
	ID            string     `json:"id"`
	CompanyID     string     `json:"companyId"`
	Name          string     `json:"name"`
	Email         string     `json:"email"`
	AccountStatus string     `json:"accountStatus"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     *time.Time `json:"updatedAt,omitempty"`
}

type employerCandidateProfileResponse struct {
	AnonymousIdentifier string   `json:"anonymousIdentifier"`
	CandidateID         *string  `json:"candidateId,omitempty"`
	Name                *string  `json:"name,omitempty"`
	Biography           *string  `json:"biography,omitempty"`
	YearsOfExperience   *int     `json:"yearsOfExperience,omitempty"`
	GithubProfile       *string  `json:"githubProfile,omitempty"`
	LinkedinProfile     *string  `json:"linkedinProfile,omitempty"`
	PortfolioLink       *string  `json:"portfolioLink,omitempty"`
	Amarat              []string `json:"amarat"`
	IdentityHidden      bool     `json:"identityHidden"`
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func makeCompanyProfileResponse(profile domain.CompanyProfile) companyProfileResponse {
	response := companyProfileResponse{
		ID: profile.ID, LegalName: profile.LegalName, DisplayName: profile.DisplayName,
		Description: profile.Description, WebsiteLink: profile.WebsiteLink, LogoURL: profile.LogoURL,
		ContactPhone: profile.ContactPhone, ContactEmail: profile.ContactEmail,
		LinkedinProfile: profile.LinkedinProfile, Approved: profile.Approved,
	}
	if profile.Postings != nil {
		response.Postings = make([]publicCompanyPostingResponse, 0, len(profile.Postings))
		for _, posting := range profile.Postings {
			response.Postings = append(response.Postings, publicCompanyPostingResponse{
				ID: posting.ID, Title: posting.Title, Description: posting.Description,
				Location: posting.Location, SeniorityLevel: posting.SeniorityLevel,
				EmploymentType: posting.EmploymentType, PublishedAt: posting.PublishedAt,
			})
		}
	}
	return response
}

func makeInterviewerProfileResponse(profile domain.InterviewerProfile) interviewerProfileResponse {
	return interviewerProfileResponse{
		ID: profile.ID, CompanyID: profile.CompanyID, Name: profile.Name, Email: profile.Email,
		AccountStatus: profile.AccountStatus, CreatedAt: profile.CreatedAt, UpdatedAt: profile.UpdatedAt,
	}
}
