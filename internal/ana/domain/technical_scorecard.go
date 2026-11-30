package domain

import "math"

// TechnicalScorecard is the unweighted test result for a submitted attempt.
type TechnicalScorecard struct {
	PassedCases     int
	TotalCases      int
	RuntimeFailures []RuntimeFailure
}

// RuntimeFailure identifies a crashed case without storing source or sandbox output.
type RuntimeFailure struct {
	QuestionID    string `json:"questionId"`
	CaseNumber    int    `json:"caseNumber"`
	SandboxStatus int    `json:"sandboxStatus"`
}

func (s TechnicalScorecard) PassRate() int {
	if s.TotalCases == 0 || len(s.RuntimeFailures) != 0 {
		return 0
	}
	return int(math.Round(100 * float64(s.PassedCases) / float64(s.TotalCases)))
}
