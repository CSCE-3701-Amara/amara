package application

import (
	"context"
	"errors"

	"github.com/CSCE-3701-Amara/amara/internal/cand/ports"
)

var (
	ErrInvalidInterestTarget = errors.New("target ID must be a UUID")
	ErrInterestTargetMissing = errors.New("target is unavailable")
)

type JobInterests struct {
	repository ports.JobInterestRepository
}

func NewJobInterests(repository ports.JobInterestRepository) *JobInterests {
	return &JobInterests{repository: repository}
}

func (s *JobInterests) ListIDs(ctx context.Context, candidateID string) (ports.JobInterestIDs, error) {
	return s.repository.ListIDs(ctx, candidateID)
}

func (s *JobInterests) SetSaved(ctx context.Context, candidateID, postingID string, saved bool) error {
	if !validUUID(postingID) {
		return ErrInvalidInterestTarget
	}
	if !saved {
		return s.repository.UnsavePosting(ctx, candidateID, postingID)
	}
	found, err := s.repository.SavePosting(ctx, candidateID, postingID)
	if err == nil && !found {
		return ErrInterestTargetMissing
	}
	return err
}

func (s *JobInterests) SetFollowed(ctx context.Context, candidateID, companyID string, followed bool) error {
	if !validUUID(companyID) {
		return ErrInvalidInterestTarget
	}
	if !followed {
		return s.repository.UnfollowCompany(ctx, candidateID, companyID)
	}
	found, err := s.repository.FollowCompany(ctx, candidateID, companyID)
	if err == nil && !found {
		return ErrInterestTargetMissing
	}
	return err
}
