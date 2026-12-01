package application

import (
	"context"
	"errors"

	"github.com/CSCE-3701-Amara/amara/internal/auth/domain"
	"github.com/CSCE-3701-Amara/amara/internal/auth/ports"
)

type EntityReports struct{ repository ports.EntityReportRepository }

func NewEntityReports(repository ports.EntityReportRepository) (*EntityReports, error) {
	if repository == nil {
		return nil, errors.New("entity report repository must not be nil")
	}
	return &EntityReports{repository: repository}, nil
}

func (s *EntityReports) Create(ctx context.Context, reporterID string, reporterType domain.AccountType, companyID string, input domain.EntityReportCreate) (domain.EntityReport, error) {
	input = input.Normalized()
	if reporterID == "" || input.Validate(string(reporterType)) != nil ||
		(reporterType == domain.AccountTypeCompany && companyID != reporterID) ||
		(reporterType != domain.AccountTypeCandidate && reporterType != domain.AccountTypeCompany) {
		return domain.EntityReport{}, domain.ErrInvalidEntityReport
	}
	return s.repository.CreateEntityReport(ctx, reporterID, reporterType, companyID, input)
}

func (s *EntityReports) List(ctx context.Context, status string, limit int32, offset int64) (domain.EntityReportPage, error) {
	if status != "" && status != domain.ReportPending && status != domain.ReportInReview && status != domain.ReportResolved && status != domain.ReportDismissed {
		return domain.EntityReportPage{}, domain.ErrInvalidEntityReport
	}
	if limit < 1 || limit > 100 || offset < 0 {
		return domain.EntityReportPage{}, domain.ErrInvalidEntityReport
	}
	return s.repository.ListEntityReports(ctx, status, limit, offset)
}

func (s *EntityReports) Resolve(ctx context.Context, id, reviewer string, resolution domain.EntityReportResolution) (domain.EntityReport, error) {
	if id == "" || reviewer == "" || resolution.Validate() != nil {
		return domain.EntityReport{}, domain.ErrInvalidEntityReport
	}
	return s.repository.ResolveEntityReport(ctx, id, reviewer, resolution)
}
