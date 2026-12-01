package domain

import "testing"

func TestAssessmentProgressCanResumeRequiresInterruptedInProgressAttempt(t *testing.T) {
	for _, test := range []struct {
		name      string
		status    AssessmentStatus
		interrupt bool
		want      bool
	}{
		{name: "supported in progress", status: AssessmentStatusInProgress, interrupt: true, want: true},
		{name: "unsupported in progress", status: AssessmentStatusInProgress, interrupt: false},
		{name: "not started", status: AssessmentStatusNotStarted, interrupt: true},
		{name: "submitted", status: AssessmentStatusSubmitted, interrupt: true},
		{name: "completed", status: AssessmentStatusCompleted, interrupt: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			progress := AssessmentProgress{Status: test.status, SupportsInterruption: test.interrupt}
			if got := progress.CanResume(); got != test.want {
				t.Fatalf("CanResume() = %v, want %v", got, test.want)
			}
		})
	}
}
