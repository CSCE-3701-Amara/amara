package domain

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

const (
	Coding              = "coding"
	ProgrammingLanguage = "programming_language"
	Behavioral          = "behavioral"
	RecordedVideo       = "recorded_video"
	English             = "english"
	Aptitude            = "aptitude"
)

var ErrModuleNotFound = errors.New("test module not found")
var ErrModuleInUse = errors.New("test module is in use")
var ErrModuleLocked = errors.New("published and copied test modules are locked")

type InvalidModuleError struct {
	Reason string
}

func (e *InvalidModuleError) Error() string { return e.Reason }

type Module struct {
	ID         string  `json:"id"`
	CompanyID  string  `json:"company_id"`
	CopiedFrom *string `json:"copied_from_module_id,omitempty"`
	Published  bool    `json:"published"`
	Shared     bool    `json:"shared"`
	Definition
}

type Definition struct {
	Name                 string              `json:"name"`
	Description          string              `json:"description,omitempty"`
	Type                 string              `json:"type"`
	Behavioral           bool                `json:"behavioral,omitempty"`
	ActiveMinutes        *int                `json:"active_minutes,omitempty"`
	CompletionWindowDays *int                `json:"completion_window_days,omitempty"`
	Threshold            *int                `json:"threshold,omitempty"`
	MinimumTestsPassed   *int                `json:"minimum_tests_passed,omitempty"`
	Questions            []Question          `json:"questions,omitempty"`
	Amarat               []Amara             `json:"amarat,omitempty"`
	Rubric               []Criterion         `json:"rubric,omitempty"`
	Library              *LibrarySelection   `json:"library,omitempty"`
	QuestionVersions     []QuestionReference `json:"question_versions,omitempty"`
}

type Amara struct {
	Name        string       `json:"name"`
	Crest       string       `json:"crest"`
	CrestURL    string       `json:"crestUrl,omitempty"`
	Domain      string       `json:"domain"`
	Description string       `json:"description"`
	Version     int          `json:"version,omitempty"`
	Levels      []AmaraLevel `json:"levels,omitempty"`
}

type AmaraLevel struct {
	Label        string `json:"label"`
	MinimumScore int    `json:"minimumScore"`
	MaximumScore int    `json:"maximumScore"`
	Description  string `json:"description,omitempty"`
}

type Question struct {
	Prompt             string     `json:"prompt"`
	Format             string     `json:"format"`
	Options            []string   `json:"options,omitempty"`
	Amara              string     `json:"amara,omitempty"`
	Competency         string     `json:"competency,omitempty"`
	ReviewerGuidance   string     `json:"reviewer_guidance,omitempty"`
	EvaluationCriteria []string   `json:"evaluation_criteria,omitempty"`
	Difficulty         string     `json:"difficulty,omitempty"`
	SampleInput        *string    `json:"sample_input,omitempty"`
	SampleOutput       *string    `json:"sample_output,omitempty"`
	TestCases          []TestCase `json:"test_cases,omitempty"`
	MinimumCasesPassed *int       `json:"minimum_cases_passed,omitempty"`
	CorrectOptions     []int      `json:"correct_options,omitempty"`
	Points             int        `json:"points,omitempty"`
	MaxResponseLength  int        `json:"max_response_length,omitempty"`
}

func (d Definition) NeedsHumanGrader() bool {
	if d.Type == Behavioral || d.Behavioral {
		return true
	}
	for _, question := range d.Questions {
		switch question.Format {
		case "short_text", "long_text", "video":
			return true
		case "multiple_choice":
			if len(question.CorrectOptions) == 0 {
				return true
			}
		}
	}
	return false
}

type QuestionReference struct {
	ID       string `json:"id"`
	Revision int    `json:"revision"`
}

type TestCase struct {
	Input          string `json:"input"`
	ExpectedOutput string `json:"expected_output"`
	Weight         int    `json:"weight"`
}

type Criterion struct {
	Description string `json:"description"`
	Amara       string `json:"amara"`
}

type LibrarySelection struct {
	Pool          []ProblemRef   `json:"pool,omitempty"`
	Problems      []ProblemRef   `json:"problems,omitempty"`
	DifficultyMix map[string]int `json:"difficulty_mix,omitempty"`
	Amara         string         `json:"amara"`
}

type ProblemRef struct {
	ModuleID string `json:"module_id"`
	Position int    `json:"position"`
}

type LibraryProblem struct {
	ProblemRef
	Difficulty string `json:"difficulty"`
	Prompt     string `json:"prompt"`
}

func (d Definition) ValidateDraft() error {
	if strings.TrimSpace(d.Name) == "" {
		return errors.New("a module name is required")
	}
	switch d.Type {
	case Coding, ProgrammingLanguage, Behavioral, RecordedVideo, English, Aptitude:
	default:
		return errors.New("invalid module type")
	}
	if d.ActiveMinutes != nil && (*d.ActiveMinutes <= 0 || *d.ActiveMinutes > 2147483647 || d.Type == RecordedVideo) {
		return errors.New("active time must be positive and is available only for non-video modules")
	}
	if d.CompletionWindowDays != nil && (*d.CompletionWindowDays < 1 || *d.CompletionWindowDays > 3650) {
		return errors.New("completion window must be between 1 and 3650 days")
	}
	if d.Behavioral && d.Type != RecordedVideo {
		return errors.New("the behavioral flag is only available for recorded video modules")
	}
	if d.Threshold != nil && (*d.Threshold < 0 || *d.Threshold > 100 || d.Type == Behavioral || d.Behavioral) {
		return errors.New("threshold must be from 0 to 100 and is unavailable for behavioral modules")
	}
	if d.MinimumTestsPassed != nil && ((d.Type != Coding && d.Type != ProgrammingLanguage) || *d.MinimumTestsPassed < 1) {
		return errors.New("minimum tests passed must be positive and is available only for code modules")
	}
	return nil
}

func (d Definition) ValidatePublication(problems []LibraryProblem) error {
	if err := d.ValidateDraft(); err != nil {
		return err
	}
	if d.Type != Behavioral && !d.Behavioral && d.Threshold == nil && d.MinimumTestsPassed == nil {
		return errors.New("scored modules require a threshold")
	}
	if len(d.Questions) == 0 && d.Library == nil {
		return errors.New("at least one question or library selection is required")
	}
	if d.Type == RecordedVideo && len(d.Rubric) == 0 {
		return errors.New("recorded video requires a rubric")
	}
	if d.Type != RecordedVideo && len(d.Rubric) != 0 {
		return errors.New("only recorded video supports a rubric")
	}
	mappings, err := newAmaraMappings(d.Amarat)
	if err != nil {
		return err
	}
	code := d.Type == Coding
	for i, question := range d.Questions {
		if err := question.validate(d.Type); err != nil {
			return fmt.Errorf("question %d: %w", i+1, err)
		}
		if err := question.ValidateCodingPublication(); err != nil {
			return fmt.Errorf("question %d: %w", i+1, err)
		}
		if d.MinimumTestsPassed != nil && question.MinimumCasesPassed == nil {
			return fmt.Errorf("question %d: minimum cases passed is required", i+1)
		}
		if code || d.Type == ProgrammingLanguage {
			if err := mappings.mark(question.Amara); err != nil {
				return fmt.Errorf("question %d: %w", i+1, err)
			}
		}
	}
	if err := mappings.markRubric(d.Rubric); err != nil {
		return err
	}
	if d.Library != nil {
		if d.Type != Coding && d.Type != ProgrammingLanguage {
			return errors.New("only code modules can select library problems")
		}
		if err := d.Library.validate(problems); err != nil {
			return err
		}
		if err := mappings.mark(d.Library.Amara); err != nil {
			return err
		}
	}
	if d.MinimumTestsPassed != nil {
		testCount := len(d.Questions)
		if d.Library != nil {
			testCount += len(d.Library.Problems)
			for _, count := range d.Library.DifficultyMix {
				testCount += count
			}
		}
		if *d.MinimumTestsPassed > testCount {
			return errors.New("minimum tests passed exceeds the module test count")
		}
	}
	if d.Type == Behavioral {
		// These awards are earned by passing manual review of the assessment.
		return nil
	}
	return mappings.validateUsed(d.Amarat)
}

type amaraMappings map[string]bool

func newAmaraMappings(amarat []Amara) (amaraMappings, error) {
	mapped := make(amaraMappings, len(amarat))
	for _, a := range amarat {
		if strings.TrimSpace(a.Name) == "" || (strings.TrimSpace(a.Crest) == "" && strings.TrimSpace(a.CrestURL) == "") ||
			strings.TrimSpace(a.Domain) == "" || strings.TrimSpace(a.Description) == "" {
			return nil, errors.New("each Amara requires a name, crest, domain, and description")
		}
		if a.Version < 0 {
			return nil, errors.New("Amara definition version cannot be negative")
		}
		if len(a.Levels) > 0 {
			levels := append([]AmaraLevel(nil), a.Levels...)
			sort.Slice(levels, func(i, j int) bool { return levels[i].MinimumScore < levels[j].MinimumScore })
			if len(levels) < 2 || levels[0].MinimumScore != 0 || levels[len(levels)-1].MaximumScore != 100 {
				return nil, errors.New("Amara levels must cover scores from 0 to 100 with at least two bands")
			}
			for i, level := range levels {
				if strings.TrimSpace(level.Label) == "" || level.MinimumScore < 0 || level.MaximumScore > 100 || level.MinimumScore > level.MaximumScore ||
					(i > 0 && levels[i-1].MaximumScore+1 != level.MinimumScore) {
					return nil, errors.New("Amara level bands must be labeled, ordered, and non-overlapping")
				}
				for j := 0; j < i; j++ {
					if strings.EqualFold(level.Label, levels[j].Label) {
						return nil, errors.New("Amara level labels must be unique")
					}
				}
			}
		}
		if _, exists := mapped[a.Name]; exists {
			return nil, errors.New("Amara names must be unique")
		}
		mapped[a.Name] = false
	}
	return mapped, nil
}

func (m amaraMappings) mark(name string) error {
	if _, exists := m[name]; !exists {
		return fmt.Errorf("unknown Amara %q", name)
	}
	m[name] = true
	return nil
}

func (m amaraMappings) markRubric(rubric []Criterion) error {
	for i, criterion := range rubric {
		if strings.TrimSpace(criterion.Description) == "" {
			return fmt.Errorf("rubric criterion %d requires a description", i+1)
		}
		if err := m.mark(criterion.Amara); err != nil {
			return fmt.Errorf("rubric criterion %d: %w", i+1, err)
		}
	}
	return nil
}

func (m amaraMappings) validateUsed(amarat []Amara) error {
	for _, a := range amarat {
		if !m[a.Name] {
			return fmt.Errorf("Amara %q requires a scored item", a.Name)
		}
	}
	return nil
}

func (q Question) validate(kind string) error {
	if strings.TrimSpace(q.Prompt) == "" {
		return errors.New("a prompt is required")
	}
	if kind == Behavioral && len(q.CorrectOptions) > 0 {
		return errors.New("behavioral questions cannot have an automatic answer key")
	}
	if kind != Behavioral && (strings.TrimSpace(q.ReviewerGuidance) != "" || len(q.EvaluationCriteria) > 0) {
		return errors.New("reviewer guidance and evaluation criteria are only available for behavioral questions")
	}
	if len([]rune(q.ReviewerGuidance)) > 4000 || len(q.EvaluationCriteria) > 12 {
		return errors.New("behavioral guidance supports at most 4,000 characters and 12 criteria")
	}
	for _, criterion := range q.EvaluationCriteria {
		if strings.TrimSpace(criterion) == "" || len([]rune(criterion)) > 300 {
			return errors.New("evaluation criteria must contain text of 1 to 300 characters")
		}
	}
	if q.Format != "multiple_choice" && len(q.Options) > 0 {
		return errors.New("options are only supported for multiple-choice questions")
	}
	if q.Format != "code" && len(q.TestCases) > 0 {
		return errors.New("test cases are only supported for code questions")
	}
	if q.Format != "code" && (q.SampleInput != nil || q.SampleOutput != nil) {
		return errors.New("sample input and output are only supported for code questions")
	}
	if q.MinimumCasesPassed != nil && (q.Format != "code" || *q.MinimumCasesPassed < 1 || *q.MinimumCasesPassed > len(q.TestCases)) {
		return errors.New("minimum cases passed must be within the code question's test case count")
	}
	if q.MaxResponseLength < 0 || q.MaxResponseLength > 20000 || (q.MaxResponseLength > 0 && q.Format != "short_text" && q.Format != "long_text") {
		return errors.New("response length must be from 1 to 20,000 and only applies to written questions")
	}
	switch kind {
	case Coding:
		if q.Format != "code" || len(q.TestCases) == 0 || strings.TrimSpace(q.Difficulty) == "" {
			return errors.New("code questions require difficulty and weighted test cases")
		}
		for _, test := range q.TestCases {
			if test.Weight <= 0 {
				return errors.New("test case weights must be positive")
			}
		}
	case ProgrammingLanguage:
		switch q.Format {
		case "code":
			if len(q.TestCases) == 0 || strings.TrimSpace(q.Difficulty) == "" {
				return errors.New("code questions require difficulty and weighted test cases")
			}
			for _, test := range q.TestCases {
				if test.Weight <= 0 {
					return errors.New("test case weights must be positive")
				}
			}
		case "multiple_choice":
			if len(q.Options) < 2 {
				return errors.New("multiple choice requires at least two options")
			}
		case "short_text", "long_text":
		default:
			return errors.New("invalid programming-language response format")
		}
	case Behavioral:
		switch q.Format {
		case "multiple_choice":
			if len(q.Options) < 2 {
				return errors.New("multiple choice requires at least two options")
			}
			for _, option := range q.Options {
				if strings.TrimSpace(option) == "" {
					return errors.New("multiple-choice options must have text")
				}
			}
		case "short_text", "long_text":
		default:
			return errors.New("invalid behavioral response format")
		}
	case RecordedVideo:
		if q.Format != "video" {
			return errors.New("recorded video requires video prompts")
		}
	case English, Aptitude:
		switch q.Format {
		case "multiple_choice":
			if len(q.Options) < 2 {
				return errors.New("multiple choice requires at least two options")
			}
			for _, option := range q.Options {
				if strings.TrimSpace(option) == "" {
					return errors.New("multiple-choice options must have text")
				}
			}
			if len(q.CorrectOptions) != 1 {
				return errors.New("single-choice questions require exactly one correct answer")
			}
			seen := map[int]bool{}
			for _, answer := range q.CorrectOptions {
				if answer < 0 || answer >= len(q.Options) || seen[answer] {
					return errors.New("answer key must reference unique available options")
				}
				seen[answer] = true
			}
			if q.Points < 1 {
				return errors.New("scored questions require positive points")
			}
		case "short_text", "long_text":
		default:
			return errors.New("invalid question format for this assessment")
		}
	default:
		return errors.New("invalid assessment type")
	}
	return nil
}

func (q Question) ValidateForAssessment(kind string) error { return q.validate(kind) }

// ValidateCodingPublication requires an example and a grading suite for each code question.
func (q Question) ValidateCodingPublication() error {
	if q.Format != "code" {
		return nil
	}
	if q.SampleInput == nil || q.SampleOutput == nil {
		return errors.New("provide both sample input and sample output")
	}
	if len(q.TestCases) < 5 {
		return errors.New("code questions require at least five test cases")
	}
	return nil
}

func (s LibrarySelection) validate(problems []LibraryProblem) error {
	if (len(s.Problems) == 0) == (len(s.DifficultyMix) == 0) {
		return errors.New("select specific problems or a random difficulty mix")
	}
	available := make(map[ProblemRef]bool, len(problems))
	counts := make(map[string]int)
	for _, problem := range problems {
		available[problem.ProblemRef] = true
		counts[problem.Difficulty]++
	}
	for _, ref := range s.Problems {
		if !available[ref] {
			return errors.New("a selected problem is unavailable or was selected twice")
		}
		delete(available, ref)
	}
	for difficulty, count := range s.DifficultyMix {
		if count <= 0 || count > counts[difficulty] {
			return fmt.Errorf("invalid library problem count for difficulty %q", difficulty)
		}
	}
	return nil
}
