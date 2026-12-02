package ports

import (
	"context"
	"errors"
)

// ErrAssistanceUnavailable means that manual authoring and review remain available.
var ErrAssistanceUnavailable = errors.New("assessment assistance is unavailable")

// ErrAssistanceQuotaExceeded requires a provider quota reset or account change.
var ErrAssistanceQuotaExceeded = errors.New("assessment assistance quota exceeded")

// AssistanceProvider returns proposals only. Callers must validate and review them
// before storing published questions or finalizing assessment evidence.
type AssistanceProvider interface {
	DraftPipeline(context.Context, PipelineDraftRequest) (PipelineGraphProposal, error)
	DraftBehavioralQuestions(context.Context, BehavioralDraftRequest) ([]BehavioralQuestionProposal, error)
	RecommendCodingProblems(context.Context, CodingSelectionRequest) ([]CodingProblemProposal, error)
	ReviewResponse(context.Context, ResponseReviewRequest) (ResponseReviewResult, error)
}

type PipelineDraftRequest struct {
	SchemaVersion          string                 `json:"schema_version"`
	ListingTitle           string                 `json:"listing_title"`
	ListingDescription     string                 `json:"listing_description"`
	DesignerInstructions   string                 `json:"designer_instructions,omitempty"`
	SeniorityLevels        []string               `json:"seniority_levels"`
	AvailableModules       []PipelineModuleOption `json:"available_modules"`
	LiveInterviewAvailable bool                   `json:"live_interview_available"`
}

type PipelineModuleOption struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Type        string `json:"type"`
}

// PipelineGraphProposal describes topology only. The adapter applies
// conservative scheduling defaults and manual advancement for every stage.
type PipelineGraphProposal struct {
	Summary string                  `json:"summary"`
	Stages  []PipelineStageProposal `json:"stages"`
	Links   []PipelineLinkProposal  `json:"links"`
}

type PipelineStageProposal struct {
	Name             string   `json:"name"`
	Type             string   `json:"type"`
	ModuleIDs        []string `json:"module_ids,omitempty"`
	Competencies     []string `json:"competencies,omitempty"`
	InterviewMinutes int      `json:"interview_minutes,omitempty"`
}

type PipelineLinkProposal struct {
	FromIndex int `json:"from_index"`
	ToIndex   int `json:"to_index"`
}

type BehavioralDraftRequest struct {
	SchemaVersion string   `json:"schema_version"`
	RoleContext   string   `json:"role_context"`
	Competencies  []string `json:"competencies"`
	Difficulty    string   `json:"difficulty"`
	Formats       []string `json:"formats"`
	Count         int      `json:"count"`
}

type BehavioralQuestionProposal struct {
	Prompt             string   `json:"prompt"`
	Format             string   `json:"format"`
	Competency         string   `json:"competency"`
	ReviewerGuidance   string   `json:"reviewer_guidance"`
	EvaluationCriteria []string `json:"evaluation_criteria"`
}

type CodingSelectionRequest struct {
	SchemaVersion      string                   `json:"schema_version"`
	EligibleVersionIDs []string                 `json:"eligible_version_ids"`
	EligibleProblems   []CodingProblemCandidate `json:"eligible_problems"`
	Skills             []string                 `json:"skills"`
	DifficultyMix      map[string]int           `json:"difficulty_mix"`
}

// CodingProblemCandidate contains only public content from a published bank
// version. It intentionally excludes private tests and expected outputs.
type CodingProblemCandidate struct {
	QuestionVersionID string   `json:"question_version_id"`
	Title             string   `json:"title"`
	Prompt            string   `json:"prompt"`
	Difficulty        string   `json:"difficulty"`
	Skills            []string `json:"skills"`
}

type CodingProblemProposal struct {
	QuestionVersionID string `json:"question_version_id"`
	Reason            string `json:"reason"`
}

type ResponseReviewRequest struct {
	SchemaVersion     string   `json:"schema_version"`
	Question          string   `json:"question"`
	Response          string   `json:"response"`
	Criteria          []string `json:"criteria"`
	ExecutionEvidence string   `json:"execution_evidence,omitempty"`
}

type ResponseObservation struct {
	Criterion         string `json:"criterion"`
	Evidence          string `json:"evidence"`
	SuggestedFeedback string `json:"suggested_feedback"`
}

type ResponseReviewResult struct {
	Observations           []ResponseObservation `json:"observations"`
	CandidateFeedbackDraft string                `json:"candidate_feedback_draft"`
}

// DisabledAssistance provides a safe default without external network calls.
type DisabledAssistance struct{}

func (DisabledAssistance) DraftBehavioralQuestions(context.Context, BehavioralDraftRequest) ([]BehavioralQuestionProposal, error) {
	return nil, ErrAssistanceUnavailable
}
func (DisabledAssistance) DraftPipeline(context.Context, PipelineDraftRequest) (PipelineGraphProposal, error) {
	return PipelineGraphProposal{}, ErrAssistanceUnavailable
}
func (DisabledAssistance) RecommendCodingProblems(context.Context, CodingSelectionRequest) ([]CodingProblemProposal, error) {
	return nil, ErrAssistanceUnavailable
}
func (DisabledAssistance) ReviewResponse(context.Context, ResponseReviewRequest) (ResponseReviewResult, error) {
	return ResponseReviewResult{}, ErrAssistanceUnavailable
}
