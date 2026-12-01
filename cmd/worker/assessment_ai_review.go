package main

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	llmadapter "github.com/CSCE-3701-Amara/amara/internal/integration/llm"
	invwdatabase "github.com/CSCE-3701-Amara/amara/internal/invw/adapters/database"
	"github.com/CSCE-3701-Amara/amara/internal/invw/ports"
)

type responseReviewer interface {
	ReviewResponse(context.Context, ports.ResponseReviewRequest) (ports.ResponseReviewResult, error)
}

func reviewAssessmentResponses(ctx context.Context, logger *slog.Logger, repo *invwdatabase.AssessmentRepository, provider responseReviewer) {
	for ctx.Err() == nil {
		source, claimed, err := repo.ClaimNextAssessmentAIReview(ctx)
		if err != nil {
			logger.Error("assessment AI review job could not be claimed", "error", err)
			if claimed {
				_ = repo.FailAssessmentAIReview(ctx, source.JobID, "invalid_review_input", false)
			}
		} else if claimed {
			result, reviewErr := provider.ReviewResponse(ctx, source.Request)
			if reviewErr != nil {
				retryable, code := assessmentAIErrorCode(reviewErr)
				if failErr := repo.FailAssessmentAIReview(ctx, source.JobID, code, retryable); failErr != nil && ctx.Err() == nil {
					logger.Error("assessment AI review failure could not be recorded", "error", failErr)
				}
			} else if !validAssessmentAIReview(source.Request, result) {
				if failErr := repo.FailAssessmentAIReview(ctx, source.JobID, "invalid_provider_output", false); failErr != nil && ctx.Err() == nil {
					logger.Error("invalid assessment AI output could not be recorded", "error", failErr)
				}
			} else if err := repo.CompleteAssessmentAIReview(ctx, source, result); err != nil {
				if errors.Is(err, invwdatabase.ErrAssessmentAIReviewConflict) {
					_ = repo.FailAssessmentAIReview(ctx, source.JobID, "review_no_longer_eligible", false)
				} else if ctx.Err() == nil {
					logger.Error("assessment AI review result could not be saved", "error", err)
				}
			}
		}
		if claimed {
			continue
		}
		// Back off after empty polls and database failures so a broken database
		// cannot turn this worker into a tight logging/query loop.
		timer := time.NewTimer(5 * time.Second)
		select {
		case <-ctx.Done():
		case <-timer.C:
		}
		timer.Stop()
	}
}

func assessmentAIErrorCode(err error) (bool, string) {
	var providerErr *llmadapter.ProviderError
	if errors.As(err, &providerErr) && providerErr.Retryable {
		return true, "provider_retryable"
	}
	return false, "provider_error"
}

func validAssessmentAIReview(request ports.ResponseReviewRequest, result ports.ResponseReviewResult) bool {
	if len(result.Observations) == 0 || len(result.Observations) > len(request.Criteria) || len(result.Observations) > 8 {
		return false
	}
	if strings.TrimSpace(result.CandidateFeedbackDraft) == "" || len([]rune(result.CandidateFeedbackDraft)) > 5000 {
		return false
	}
	criteria := make(map[string]struct{}, len(request.Criteria))
	for _, criterion := range request.Criteria {
		criteria[strings.ToLower(strings.TrimSpace(criterion))] = struct{}{}
	}
	seen := make(map[string]struct{}, len(result.Observations))
	for _, observation := range result.Observations {
		criterion := strings.ToLower(strings.TrimSpace(observation.Criterion))
		if _, exists := criteria[criterion]; !exists || criterion == "" {
			return false
		}
		if _, exists := seen[criterion]; exists {
			return false
		}
		seen[criterion] = struct{}{}
		if strings.TrimSpace(observation.Evidence) == "" || len([]rune(observation.Evidence)) > 2000 ||
			strings.TrimSpace(observation.SuggestedFeedback) == "" || len([]rune(observation.SuggestedFeedback)) > 2000 {
			return false
		}
	}
	return true
}
