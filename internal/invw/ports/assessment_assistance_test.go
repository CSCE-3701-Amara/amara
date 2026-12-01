package ports

import (
	"context"
	"errors"
	"testing"
)

func TestDisabledAssistanceReturnsNoProposals(t *testing.T) {
	var provider AssistanceProvider = DisabledAssistance{}
	questions, err := provider.DraftBehavioralQuestions(context.Background(), BehavioralDraftRequest{Count: 1})
	if !errors.Is(err, ErrAssistanceUnavailable) || len(questions) != 0 {
		t.Fatalf("questions=%v err=%v", questions, err)
	}
	problems, err := provider.RecommendCodingProblems(context.Background(), CodingSelectionRequest{EligibleVersionIDs: []string{"eligible"}})
	if !errors.Is(err, ErrAssistanceUnavailable) || len(problems) != 0 {
		t.Fatalf("problems=%v err=%v", problems, err)
	}
	observations, err := provider.ReviewResponse(context.Background(), ResponseReviewRequest{Response: "answer"})
	if !errors.Is(err, ErrAssistanceUnavailable) || len(observations) != 0 {
		t.Fatalf("observations=%v err=%v", observations, err)
	}
}
