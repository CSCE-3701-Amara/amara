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
	ApplicationID      string          `json:"applicationId"`
	CandidateReference string          `json:"candidateReference"`
	IdentityRevealed   bool            `json:"identityRevealed"`
	BehavioralScore    *int            `json:"behavioralScore"`
	Attempts           []ReportAttempt `json:"assessments"`
}

type ReportAttempt struct {
	ID               string           `json:"id"`
	SubmittedAt      time.Time        `json:"submittedAt"`
	PassedCases      int              `json:"passedCases"`
	TotalCases       int              `json:"totalCases"`
	PassRateScore    int              `json:"passRateScore"`
	SlowestRuntimeMs *int64           `json:"slowestRuntimeMs"`
	PeakMemoryBytes  *int64           `json:"peakMemoryBytes"`
	IntegrityScore   *int             `json:"integrityScore"`
	Questions        ExecutionMetrics `json:"questions"`
}
