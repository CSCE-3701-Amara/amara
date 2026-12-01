package domain

import (
	"errors"
	"time"
)

const MaxSupportingDocumentBytes = 10 << 20

var (
	ErrDocumentExtractionUnavailable = errors.New("document extraction unavailable")
	ErrInvalidSupportingDocument     = errors.New("invalid supporting document")
	ErrSupportingDocumentNotFound    = errors.New("supporting document not found")
)

type SupportingDocument struct {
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
