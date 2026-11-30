package domain

import (
	"errors"
	"time"
)

var (
	ErrReportNotFound        = errors.New("evaluation report application is unavailable")
	ErrReportMetricsPending  = errors.New("evaluation report metrics are pending")
	ErrReportIntegrityReview = errors.New("evaluation report requires integrity review")
)

type EvaluationReport struct {
	ApplicationID      string
	CandidateReference string
	IdentityRevealed   bool
	Attempts           []ReportAttempt
}

type ReportAttempt struct {
	ID               string
	SubmittedAt      time.Time
	PassedCases      int
	TotalCases       int
	PassRateScore    int
	SlowestRuntimeMs *int64
	PeakMemoryBytes  *int64
	IntegrityScore   *int
	Questions        ExecutionMetrics
}
