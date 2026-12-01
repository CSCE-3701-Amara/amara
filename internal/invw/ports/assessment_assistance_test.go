package ports

import (
	"context"
	"errors"
	"testing"
)

func TestDisabledAssistanceReturnsNoProposals(t *testing.T) {
	var provider AssistanceProvider = DisabledAssistance{}
	pipeline, err := provider.DraftPipeline(context.Background(), PipelineDraftRequest{ListingTitle: "Engineer"})
	if !errors.Is(err, ErrAssistanceUnavailable) || len(pipeline.Stages) != 0 || len(pipeline.Links) != 0 {
		t.Fatalf("pipeline=%+v err=%v", pipeline, err)
	}
	questions, err := provider.DraftBehavioralQuestions(context.Background(), BehavioralDraftRequest{Count: 1})
	if !errors.Is(err, ErrAssistanceUnavailable) || len(questions) != 0 {
		t.Fatalf("questions=%v err=%v", questions, err)
	}
	problems, err := provider.RecommendCodingProblems(context.Background(), CodingSelectionRequest{EligibleVersionIDs: []string{"eligible"}})
	if !errors.Is(err, ErrAssistanceUnavailable) || len(problems) != 0 {
		t.Fatalf("problems=%v err=%v", problems, err)
	}
	review, err := provider.ReviewResponse(context.Background(), ResponseReviewRequest{Response: "answer"})
	if !errors.Is(err, ErrAssistanceUnavailable) || len(review.Observations) != 0 || review.CandidateFeedbackDraft != "" {
		t.Fatalf("review=%+v err=%v", review, err)
	}
}
