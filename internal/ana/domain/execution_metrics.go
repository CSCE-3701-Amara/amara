package domain

type QuestionExecutionMetrics struct {
	QuestionID         string                 `json:"questionId"`
	ComplexityEstimate string                 `json:"complexityEstimate"`
	Cases              []CaseExecutionMetrics `json:"cases"`
}

type CaseExecutionMetrics struct {
	RuntimeMs          *int64 `json:"runtimeMs"`
	PeakMemoryBytes    *int64 `json:"peakMemoryBytes"`
	TimedOut           bool   `json:"timedOut,omitempty"`
	RuntimeErrorStatus int    `json:"runtimeErrorStatus,omitempty"`
}

type ExecutionMetrics []QuestionExecutionMetrics

// Peaks returns the largest reported measurements, including partial measurements
// from failed cases. A missing measurement remains unknown.
func (m ExecutionMetrics) Peaks() (runtime, memory *int64) {
	for _, question := range m {
		for _, run := range question.Cases {
			if run.RuntimeMs != nil && (runtime == nil || *run.RuntimeMs > *runtime) {
				runtime = run.RuntimeMs
			}
			if run.PeakMemoryBytes != nil && (memory == nil || *run.PeakMemoryBytes > *memory) {
				memory = run.PeakMemoryBytes
			}
		}
	}
	return runtime, memory
}
