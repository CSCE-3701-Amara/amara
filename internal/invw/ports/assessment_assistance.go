package ports

import (
	"context"
	"errors"
)

// ErrAssistanceUnavailable means that manual authoring and review remain available.
var ErrAssistanceUnavailable = errors.New("assessment assistance is unavailable")

// AssistanceProvider returns proposals only. Callers must validate and review them
// before storing published questions or finalizing assessment evidence.
type AssistanceProvider interface {
	DraftBehavioralQuestions(context.Context, BehavioralDraftRequest) ([]BehavioralQuestionProposal, error)
	RecommendCodingProblems(context.Context, CodingSelectionRequest) ([]CodingProblemProposal, error)
	ReviewResponse(context.Context, ResponseReviewRequest) ([]ResponseObservation, error)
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
	SchemaVersion      string         `json:"schema_version"`
	EligibleVersionIDs []string       `json:"eligible_version_ids"`
	Skills             []string       `json:"skills"`
	DifficultyMix      map[string]int `json:"difficulty_mix"`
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

// DisabledAssistance provides a safe default without external network calls.
type DisabledAssistance struct{}

func (DisabledAssistance) DraftBehavioralQuestions(context.Context, BehavioralDraftRequest) ([]BehavioralQuestionProposal, error) {
	return nil, ErrAssistanceUnavailable
}
func (DisabledAssistance) RecommendCodingProblems(context.Context, CodingSelectionRequest) ([]CodingProblemProposal, error) {
	return nil, ErrAssistanceUnavailable
}
func (DisabledAssistance) ReviewResponse(context.Context, ResponseReviewRequest) ([]ResponseObservation, error) {
	return nil, ErrAssistanceUnavailable
}
