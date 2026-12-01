package domain

import (
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	ReportCandidate = "candidate"
	ReportCompany   = "company"
	ReportPending   = "pending"
	ReportInReview  = "in_review"
	ReportResolved  = "resolved"
	ReportDismissed = "dismissed"
)

var (
	ErrInvalidEntityReport        = errors.New("invalid entity report")
	ErrEntityReportTargetNotFound = errors.New("entity report target not found")
	ErrEntityReportExists         = errors.New("an active report for this target already exists")
	ErrEntityReportNotFound       = errors.New("entity report not found")
	ErrEntityReportReviewed       = errors.New("entity report is already closed")
)

type EntityReportCreate struct {
	TargetType  string
	TargetID    string
	Reason      string
	EvidenceURL string
}

type EntityReport struct {
	ID              string    `json:"id"`
	ReporterID      string    `json:"reporterId"`
	ReporterType    string    `json:"reporterType"`
	TargetID        string    `json:"targetId"`
	TargetType      string    `json:"targetType"`
	TargetLabel     string    `json:"targetLabel"`
	Reason          string    `json:"reason"`
	EvidenceURL     *string   `json:"evidenceUrl,omitempty"`
	Status          string    `json:"status"`
	ResolutionNotes *string   `json:"resolutionNotes,omitempty"`
	ReviewerID      *string   `json:"reviewerId,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type EntityReportPage struct {
	Data       []EntityReport                `json:"data"`
	Pagination CompanyRegistrationPagination `json:"pagination"`
}

type EntityReportResolution struct {
	Status string
	Notes  string
}

func (input EntityReportCreate) Normalized() EntityReportCreate {
	input.TargetType = strings.TrimSpace(input.TargetType)
	input.TargetID = strings.TrimSpace(input.TargetID)
	input.Reason = strings.TrimSpace(input.Reason)
	input.EvidenceURL = strings.TrimSpace(input.EvidenceURL)
	return input
}

func (input EntityReportCreate) Validate(reporterType string) error {
	if reporterType != ReportCandidate && reporterType != ReportCompany ||
		input.TargetType != ReportCandidate && input.TargetType != ReportCompany ||
		reporterType == input.TargetType || input.TargetID == "" ||
		utf8.RuneCountInString(input.Reason) < 10 || utf8.RuneCountInString(input.Reason) > 4000 || strings.ContainsRune(input.Reason, 0) ||
		utf8.RuneCountInString(input.EvidenceURL) > 2000 {
		return ErrInvalidEntityReport
	}
	if input.EvidenceURL != "" {
		parsed, err := url.ParseRequestURI(input.EvidenceURL)
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" || parsed.User != nil {
			return ErrInvalidEntityReport
		}
	}
	return nil
}

func (resolution EntityReportResolution) Validate() error {
	if resolution.Status != ReportInReview && resolution.Status != ReportResolved && resolution.Status != ReportDismissed {
		return ErrInvalidEntityReport
	}
	if resolution.Status != ReportInReview && (strings.TrimSpace(resolution.Notes) == "" || utf8.RuneCountInString(resolution.Notes) > 2000) {
		return ErrInvalidEntityReport
	}
	if utf8.RuneCountInString(resolution.Notes) > 2000 || strings.ContainsRune(resolution.Notes, 0) {
		return ErrInvalidEntityReport
	}
	return nil
}
