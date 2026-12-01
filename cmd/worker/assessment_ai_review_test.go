package main

import (
	"testing"

	"github.com/CSCE-3701-Amara/amara/internal/invw/ports"
)

func TestAssessmentAIReviewOutputMustUseSuppliedCriteriaAndBeBounded(t *testing.T) {
	request := ports.ResponseReviewRequest{Criteria: []string{"Clarity", "Evidence"}}
	result := ports.ResponseReviewResult{
		Observations: []ports.ResponseObservation{{
			Criterion: "Clarity", Evidence: "The response explains the tradeoff.",
			SuggestedFeedback: "State the main tradeoff first.",
		}},
		CandidateFeedbackDraft: "Your answer gives a concrete example.",
	}
	if !validAssessmentAIReview(request, result) {
		t.Fatal("valid review output was rejected")
	}
	result.Observations[0].Criterion = "Hiring recommendation"
	if validAssessmentAIReview(request, result) {
		t.Fatal("output outside the supplied rubric was accepted")
	}
	result.Observations[0].Criterion = "Clarity"
	result.Observations = append(result.Observations, result.Observations[0])
	if validAssessmentAIReview(request, result) {
		t.Fatal("duplicate criterion output was accepted")
	}
	result.Observations = result.Observations[:1]
	result.CandidateFeedbackDraft = ""
	if validAssessmentAIReview(request, result) {
		t.Fatal("empty candidate feedback draft was accepted")
	}
}
