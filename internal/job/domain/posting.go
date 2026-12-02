package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	PostingDraft     = "draft"
	PostingPublished = "published"
	PostingArchived  = "archived"
)

var ErrPostingNotFound = errors.New("job posting not found")
var ErrPostingCompanyNotFound = errors.New("posting company not found")
var ErrExperienceThresholdLocked = errors.New("minimum years of experience cannot be changed after the first application")

var ErrInvalidPosting = errors.New("invalid job posting")
var ErrInvalidTransition = errors.New("invalid job posting state transition")
var ErrDeadlineExtensionClosed = errors.New("application deadline has passed and cannot be extended")

// Posting is the JOB-owned management view of a posting and its screening data.
type Posting struct {
	ID                       string        `json:"id"`
	CompanyID                string        `json:"company_id"`
	Title                    string        `json:"title"`
	Description              *string       `json:"description"`
	Language                 *string       `json:"language"`
	Currency                 *string       `json:"currency"`
	SeniorityLevel           string        `json:"seniority_level"`
	EmploymentType           string        `json:"employment_type"`
	WorkMode                 *string       `json:"work_mode"`
	Location                 *string       `json:"location"`
	Tags                     []string      `json:"tags"`
	SalaryMin                *int32        `json:"salary_min"`
	SalaryMax                *int32        `json:"salary_max"`
	SalaryVisible            *bool         `json:"salary_visible"`
	OpenPositions            *int32        `json:"open_positions"`
	ApplicationOpening       *time.Time    `json:"application_opening"`
	ApplicationDeadline      *time.Time    `json:"application_deadline"`
	MaxApplications          *int32        `json:"max_applications"`
	MinimumYearsOfExperience *int32        `json:"minimum_years_of_experience"`
	FinalistTarget           *int32        `json:"finalist_target"`
	Status                   string        `json:"status"`
	LastAutosavedAt          *time.Time    `json:"last_autosaved_at"`
	PublishedAt              *time.Time    `json:"published_at"`
	ArchivedAt               *time.Time    `json:"archived_at"`
	CreatedAt                time.Time     `json:"created_at"`
	UpdatedAt                time.Time     `json:"updated_at"`
	Requirements             []Requirement `json:"requirements"`
	Amarat                   []Amara       `json:"amarat"`
}

type Requirement struct {
	ID   string `json:"id,omitempty"`
	Text string `json:"text"`
	Type string `json:"requirement_type"`
}

type Amara struct {
	ID          string  `json:"id,omitempty"`
	Title       string  `json:"title"`
	Description *string `json:"description,omitempty"`
}

func (p Posting) Normalized() Posting {
	p.Title = strings.TrimSpace(p.Title)
	p.SeniorityLevel = strings.TrimSpace(p.SeniorityLevel)
	p.EmploymentType = strings.ToLower(strings.TrimSpace(p.EmploymentType))
	if p.WorkMode != nil {
		workMode := strings.ToLower(strings.TrimSpace(*p.WorkMode))
		if workMode == "" {
			p.WorkMode = nil
		} else {
			p.WorkMode = &workMode
		}
	}
	tags := make([]string, 0, len(p.Tags))
	seenTags := make(map[string]struct{}, len(p.Tags))
	for _, tag := range p.Tags {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}
		key := strings.ToLower(tag)
		if _, exists := seenTags[key]; exists {
			continue
		}
		seenTags[key] = struct{}{}
		tags = append(tags, tag)
	}
	p.Tags = tags

	for i := range p.Requirements {
		p.Requirements[i].Text = strings.TrimSpace(p.Requirements[i].Text)
		p.Requirements[i].Type = strings.ToLower(strings.TrimSpace(p.Requirements[i].Type))
		// Older clients can still submit free text under the legacy type.
		if p.Requirements[i].Type == "must_have" {
			p.Requirements[i].Type = "nice_to_have"
		}
	}
	for i := range p.Amarat {
		p.Amarat[i].Title = strings.TrimSpace(p.Amarat[i].Title)
	}
	return p
}

// ValidateForSave enforces this feature's required fields without changing the
// nullability of the pre-existing database columns.
func (p Posting) ValidateForSave() error {
	p = p.Normalized()
	if p.Title == "" {
		return fmt.Errorf("%w: title is required", ErrInvalidPosting)
	}
	if p.SeniorityLevel == "" {
		return fmt.Errorf("%w: seniority_level is required", ErrInvalidPosting)
	}
	if p.EmploymentType != "full-time" && p.EmploymentType != "part-time" {
		return fmt.Errorf("%w: employment_type must be full-time or part-time", ErrInvalidPosting)
	}
	if p.WorkMode == nil {
		return fmt.Errorf("%w: work_mode is required", ErrInvalidPosting)
	}
	if *p.WorkMode != "onsite" && *p.WorkMode != "hybrid" && *p.WorkMode != "remote" {
		return fmt.Errorf("%w: work_mode must be onsite, hybrid, or remote", ErrInvalidPosting)
	}
	if len(p.Tags) > 10 {
		return fmt.Errorf("%w: at most 10 tags are allowed", ErrInvalidPosting)
	}
	if p.MinimumYearsOfExperience != nil && *p.MinimumYearsOfExperience < 0 {
		return fmt.Errorf("%w: minimum_years_of_experience cannot be negative", ErrInvalidPosting)
	}
	if p.SalaryMin != nil && *p.SalaryMin < 0 || p.SalaryMax != nil && *p.SalaryMax < 0 {
		return fmt.Errorf("%w: salary values cannot be negative", ErrInvalidPosting)
	}
	if p.SalaryMin != nil && p.SalaryMax != nil && *p.SalaryMin > *p.SalaryMax {
		return fmt.Errorf("%w: salary_min cannot exceed salary_max", ErrInvalidPosting)
	}
	if p.OpenPositions == nil || *p.OpenPositions < 1 {
		return fmt.Errorf("%w: open_positions is required and must be positive", ErrInvalidPosting)
	}
	if p.FinalistTarget != nil && *p.FinalistTarget < 1 {
		return fmt.Errorf("%w: finalist_target must be positive", ErrInvalidPosting)
	}
	if p.MaxApplications != nil && *p.MaxApplications < 1 {
		return fmt.Errorf("%w: max_applications must be positive", ErrInvalidPosting)
	}
	if p.ApplicationOpening != nil && p.ApplicationDeadline != nil && !p.ApplicationDeadline.After(*p.ApplicationOpening) {
		return fmt.Errorf("%w: application_deadline must be after application_opening", ErrInvalidPosting)
	}
	for i := range p.Requirements {
		p.Requirements[i].Text = strings.TrimSpace(p.Requirements[i].Text)
		if p.Requirements[i].Text == "" {
			return fmt.Errorf("%w: requirement text is required", ErrInvalidPosting)
		}
		if p.Requirements[i].Type != "nice_to_have" {
			return fmt.Errorf("%w: free-text requirements must use nice_to_have", ErrInvalidPosting)
		}
	}
	seen := make(map[string]struct{}, len(p.Amarat))
	for i := range p.Amarat {
		p.Amarat[i].Title = strings.TrimSpace(p.Amarat[i].Title)
		if p.Amarat[i].Title == "" {
			return fmt.Errorf("%w: Amara title is required", ErrInvalidPosting)
		}
		key := strings.ToLower(p.Amarat[i].Title)
		if _, exists := seen[key]; exists {
			return fmt.Errorf("%w: Amara titles must be unique within a posting", ErrInvalidPosting)
		}
		seen[key] = struct{}{}
	}
	return nil
}

func (p Posting) ValidateForCreate() error {
	if p.ApplicationOpening == nil {
		return fmt.Errorf("%w: application_opening is required", ErrInvalidPosting)
	}
	return p.ValidateForSave()
}
