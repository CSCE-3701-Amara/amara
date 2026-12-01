package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/ana/domain"
)

type reportSourceStub struct {
	queued, cleared int
	loadErr         error
}

func (s *reportSourceStub) Load(context.Context, string, string) (domain.EvaluationReport, error) {
	return domain.EvaluationReport{}, s.loadErr
}
func (s *reportSourceStub) QueueFailure(context.Context, string, string) error {
	s.queued++
	return nil
}
func (s *reportSourceStub) ClearFailure(context.Context, string, string) error {
	s.cleared++
	return nil
}
func (s *reportSourceStub) FailureAt(context.Context, string, string) (*time.Time, error) {
	return nil, nil
}

func TestReportRenderRetries(t *testing.T) {
	for _, successOn := range []int{0, 4} {
		source := &reportSourceStub{}
		calls := 0
		reports := NewEvaluationReports(source, func(domain.EvaluationReport) ([]byte, error) {
			calls++
			if calls == successOn {
				return []byte("report"), nil
			}
			return nil, errors.New("render failed")
		})
		data, err := reports.Generate(t.Context(), "company", "application")
		if calls != 4 {
			t.Fatalf("render calls = %d, want 4", calls)
		}
		if successOn == 0 && (!errors.Is(err, ErrReportRender) || source.queued != 1 || source.cleared != 0) {
			t.Fatalf("exhausted retries = %v, source = %+v", err, source)
		}
		if successOn == 4 && (err != nil || string(data) != "report" || source.queued != 0 || source.cleared != 1) {
			t.Fatalf("successful retry = %v, data %q, source = %+v", err, data, source)
		}
	}
}

func TestReportHonorsAuthorizationAndReview(t *testing.T) {
	for _, blocked := range []error{domain.ErrReportNotFound, domain.ErrReportIntegrityReview, domain.ErrReportMetricsPending} {
		source := &reportSourceStub{loadErr: blocked}
		reports := NewEvaluationReports(source, func(domain.EvaluationReport) ([]byte, error) {
			t.Fatal("attempted to render report without permitted metrics")
			return nil, nil
		})
		if _, err := reports.Generate(t.Context(), "company", "application"); !errors.Is(err, blocked) || source.queued != 0 {
			t.Fatalf("blocked report error = %v, source = %+v", err, source)
		}
	}
}
