package application

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/ana/domain"
)

var ErrReportRender = errors.New("evaluation report could not be generated")

type ReportSource interface {
	Load(ctx context.Context, companyID, applicationID string) (domain.EvaluationReport, error)
	QueueFailure(ctx context.Context, companyID, applicationID string) error
	ClearFailure(ctx context.Context, companyID, applicationID string) error
	FailureAt(ctx context.Context, companyID, applicationID string) (*time.Time, error)
}

type EvaluationReports struct {
	source ReportSource
	render func(domain.EvaluationReport) ([]byte, error)
}

func NewEvaluationReports(source ReportSource, render func(domain.EvaluationReport) ([]byte, error)) *EvaluationReports {
	return &EvaluationReports{source: source, render: render}
}

func (r *EvaluationReports) Generate(ctx context.Context, companyID, applicationID string) ([]byte, error) {
	report, err := r.source.Load(ctx, companyID, applicationID)
	if err != nil {
		return nil, err
	}
	for range 4 { // The initial attempt and up to three render retries.
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		data, renderErr := r.render(report)
		if renderErr == nil {
			if err := r.source.ClearFailure(ctx, companyID, applicationID); err != nil {
				return nil, err
			}
			return data, nil
		}
		err = renderErr
	}
	return nil, errors.Join(ErrReportRender, err, r.source.QueueFailure(ctx, companyID, applicationID))
}

func (r *EvaluationReports) GenerateJSON(ctx context.Context, companyID, applicationID string) ([]byte, error) {
	report, err := r.source.Load(ctx, companyID, applicationID)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(report)
	if err != nil {
		return nil, err
	}
	return data, nil
}

func (r *EvaluationReports) FailureAt(ctx context.Context, companyID, applicationID string) (*time.Time, error) {
	return r.source.FailureAt(ctx, companyID, applicationID)
}
