package application

import (
	"context"

	"github.com/CSCE-3701-Amara/amara/internal/job/domain"
	"github.com/CSCE-3701-Amara/amara/internal/job/ports"
)

type PostingReport struct {
	repository ports.PostingReportRepository
}

func NewPostingReport(repository ports.PostingReportRepository) *PostingReport {
	return &PostingReport{repository: repository}
}

func (s *PostingReport) Load(ctx context.Context) (domain.AdminReport, error) {
	report, err := s.repository.Load(ctx)
	if err != nil {
		return domain.AdminReport{}, err
	}
	report.CountsByStatus = withZeroStatuses(report.CountsByStatus, domain.PostingDraft, domain.PostingPublished, domain.PostingArchived)
	report.ApplicationCountsByStatus = withZeroStatuses(report.ApplicationCountsByStatus, domain.ApplicationAdmitted, domain.ApplicationScreenedOut)
	report.CompanyRegistrationCountsByStatus = withZeroStatuses(report.CompanyRegistrationCountsByStatus, "pending_review", "approved", "rejected")
	report.AccountCounts = withZeroStatuses(report.AccountCounts, "companies", "candidates", "interviewers")
	return report, nil
}

func withZeroStatuses(counts map[string]int64, statuses ...string) map[string]int64 {
	if counts == nil {
		counts = make(map[string]int64, len(statuses))
	}
	for _, status := range statuses {
		if _, exists := counts[status]; !exists {
			counts[status] = 0
		}
	}
	return counts
}
