package pdf

import (
	"bytes"
	"testing"
	"time"

	"github.com/CSCE-3701-Amara/amara/internal/ana/domain"
)

func TestRenderEvaluationReport(t *testing.T) {
	report := domain.EvaluationReport{
		ApplicationID:      "00000000-0000-4000-8000-000000000001",
		CandidateReference: "00000000-0000-4000-8000-000000000002",
		Attempts: []domain.ReportAttempt{{
			ID: "00000000-0000-4000-8000-000000000003", SubmittedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
			PassRateScore: 75, PassedCases: 3, TotalCases: 4,
			Questions: domain.ExecutionMetrics{{ComplexityEstimate: "O(n)"}},
		}},
	}
	data, err := RenderEvaluationReport(report)
	if err != nil || !bytes.HasPrefix(data, []byte("%PDF-")) || !bytes.Contains(data, []byte("%%EOF")) {
		t.Fatalf("expected complete PDF, generated %d bytes, error %v", len(data), err)
	}
}
