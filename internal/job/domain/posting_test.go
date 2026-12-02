package domain

import (
	"errors"
	"testing"
	"time"
)

func int32Pointer(value int32) *int32 { return &value }

func validPostingForValidation() Posting {
	opening := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	deadline := opening.Add(time.Hour)
	workMode := "remote"
	return Posting{
		Title: "Engineer", SeniorityLevel: "junior", EmploymentType: "full-time", WorkMode: &workMode, OpenPositions: int32Pointer(1),
		ApplicationOpening: &opening, ApplicationDeadline: &deadline,
	}
}

func TestPostingValidateForSaveBoundaries(t *testing.T) {
	base := validPostingForValidation()
	base.MinimumYearsOfExperience = int32Pointer(0)
	base.SalaryMin, base.SalaryMax = int32Pointer(0), int32Pointer(0)
	base.OpenPositions, base.MaxApplications, base.FinalistTarget = int32Pointer(1), int32Pointer(1), int32Pointer(1)
	base.Tags = []string{"tag-1", "tag-2", "tag-3", "tag-4", "tag-5", "tag-6", "tag-7", "tag-8", "tag-9", "tag-10"}
	if err := base.ValidateForCreate(); err != nil {
		t.Fatalf("valid lower bounds and ten tags rejected: %v", err)
	}

	tests := []struct {
		name   string
		mutate func(*Posting)
	}{
		{"negative minimum experience", func(p *Posting) { p.MinimumYearsOfExperience = int32Pointer(-1) }},
		{"negative minimum salary", func(p *Posting) { p.SalaryMin = int32Pointer(-1) }},
		{"negative maximum salary", func(p *Posting) { p.SalaryMax = int32Pointer(-1) }},
		{"minimum salary exceeds maximum", func(p *Posting) { p.SalaryMin, p.SalaryMax = int32Pointer(101), int32Pointer(100) }},
		{"missing positions", func(p *Posting) { p.OpenPositions = nil }},
		{"zero positions", func(p *Posting) { p.OpenPositions = int32Pointer(0) }},
		{"zero application cap", func(p *Posting) { p.MaxApplications = int32Pointer(0) }},
		{"zero finalist target", func(p *Posting) { p.FinalistTarget = int32Pointer(0) }},
		{"missing work mode", func(p *Posting) { p.WorkMode = nil }},
		{"blank work mode", func(p *Posting) { value := "  "; p.WorkMode = &value }},
		{"legacy combined employment type", func(p *Posting) { p.EmploymentType = "remote full-time" }},
		{"unsupported employment type", func(p *Posting) { p.EmploymentType = "contract" }},
		{"invalid work mode", func(p *Posting) { value := "remote-ish"; p.WorkMode = &value }},
		{"too many tags", func(p *Posting) {
			p.Tags = []string{"one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven"}
		}},
		{"deadline equals opening", func(p *Posting) { p.ApplicationDeadline = p.ApplicationOpening }},
		{"blank requirement", func(p *Posting) { p.Requirements = []Requirement{{Text: "   ", Type: "nice_to_have"}} }},
		{"unsupported requirement type", func(p *Posting) { p.Requirements = []Requirement{{Text: "Degree", Type: "required"}} }},
		{"duplicate Amara title ignoring case", func(p *Posting) { p.Amarat = []Amara{{Title: "Ownership"}, {Title: " ownership "}} }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			posting := validPostingForValidation()
			test.mutate(&posting)
			if err := posting.ValidateForSave(); !errors.Is(err, ErrInvalidPosting) {
				t.Fatalf("ValidateForSave() = %v, want ErrInvalidPosting", err)
			}
		})
	}
}

func TestPostingCreateRequiresOpeningButSaveAllowsDraftWithoutOne(t *testing.T) {
	posting := validPostingForValidation()
	posting.ApplicationOpening = nil
	if err := posting.ValidateForSave(); err != nil {
		t.Fatalf("draft save without application opening: %v", err)
	}
	if err := posting.ValidateForCreate(); !errors.Is(err, ErrInvalidPosting) {
		t.Fatalf("create without opening = %v, want ErrInvalidPosting", err)
	}
}

func TestPostingNormalizationKeepsFirstTagSpellingAndLegacyRequirementMapping(t *testing.T) {
	posting := Posting{
		Title: " Engineer ", EmploymentType: " FULL-TIME ",
		Tags:         []string{" Go ", "go", "  ", "Backend"},
		Requirements: []Requirement{{Text: " Degree ", Type: " MUST_HAVE "}},
	}
	got := posting.Normalized()
	if got.Title != "Engineer" || got.EmploymentType != "full-time" {
		t.Fatalf("normalized posting fields = title %q, employment %q", got.Title, got.EmploymentType)
	}
	if len(got.Tags) != 2 || got.Tags[0] != "Go" || got.Tags[1] != "Backend" {
		t.Fatalf("normalized tags = %#v", got.Tags)
	}
	if len(got.Requirements) != 1 || got.Requirements[0].Text != "Degree" || got.Requirements[0].Type != "nice_to_have" {
		t.Fatalf("normalized requirements = %#v", got.Requirements)
	}
}

func TestPostingDraftEmploymentAndWorkModes(t *testing.T) {
	for _, employment := range []string{"full-time", "part-time"} {
		for _, mode := range []string{"onsite", "hybrid", "remote"} {
			posting := validPostingForValidation()
			posting.EmploymentType = employment
			posting.WorkMode = &mode
			if err := posting.ValidateForSave(); err != nil {
				t.Fatalf("%s/%s: %v", employment, mode, err)
			}
		}
	}
}
