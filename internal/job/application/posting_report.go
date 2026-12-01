package application

import (
	"context"
	"maps"

	"github.com/CSCE-3701-Amara/amara/internal/job/domain"
	"github.com/CSCE-3701-Amara/amara/internal/job/ports"
)

type PostingReport struct {
	repository ports.PostingReportRepository
}

func NewPostingReport(repository ports.PostingReportRepository) *PostingReport {
	return &PostingReport{repository: repository}
}

func (s *PostingReport) CountByStatus(ctx context.Context) (map[string]int64, error) {
	counts, err := s.repository.CountByStatus(ctx)
	if err != nil {
		return nil, err
	}
	report := map[string]int64{
		domain.PostingDraft:     0,
		domain.PostingPublished: 0,
		domain.PostingArchived:  0,
	}
	maps.Copy(report, counts)
	return report, nil
}
