package domain

import (
	"errors"
	"time"
)

const MaxSupportingDocumentBytes = 10 << 20

var (
	ErrDocumentExtractionUnavailable = errors.New("document extraction unavailable")
	ErrInvalidDocumentVisibility     = errors.New("invalid document visibility")
	ErrInvalidSupportingDocument     = errors.New("invalid supporting document")
	ErrSupportingDocumentNotFound    = errors.New("supporting document not found")
)

type SupportingDocument struct {
	Visibility string    `json:"visibility"`
	ID         string    `json:"id"`
	Filename   string    `json:"filename"`
	MediaType  string    `json:"mediaType"`
	SizeBytes  int64     `json:"sizeBytes"`
	UploadedAt time.Time `json:"uploadedAt"`
}

type SupportingDocumentContent struct {
	SupportingDocument
	Content []byte
}

type ProfileFieldSuggestions struct {
	Name              *string `json:"name,omitempty"`
	PhoneNumber       *string `json:"phoneNumber,omitempty"`
	Email             *string `json:"email,omitempty"`
	GithubProfile     *string `json:"githubProfile,omitempty"`
	LinkedinProfile   *string `json:"linkedinProfile,omitempty"`
	PortfolioLink     *string `json:"portfolioLink,omitempty"`
	YearsOfExperience *int    `json:"yearsOfExperience,omitempty"`
}

const (
	DocumentPrivate = "company_only"
	DocumentTeam    = "company_and_interviewers"
	DocumentPublic  = "public"
)

func ValidDocumentVisibility(accountType AccountType, visibility string) bool {
	switch accountType {
	case AccountTypeCandidate:
		return visibility == DocumentPublic
	case AccountTypeCompany:
		return visibility == DocumentPrivate || visibility == DocumentTeam || visibility == DocumentPublic
	case AccountTypeInterviewer:
		return visibility == DocumentPrivate
	default:
		return false
	}
}
