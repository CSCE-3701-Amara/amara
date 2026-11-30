package domain

// CodeGradingResult is the output of one completed sandbox test case.
type CodeGradingResult struct {
	Output             string `json:"stdout"`
	Succeeded          bool   `json:"succeeded"`
	RuntimeMs          *int64 `json:"runtimeMs"`
	PeakMemoryBytes    *int64 `json:"peakMemoryBytes"`
	RuntimeErrorStatus int    `json:"-"`
	TimedOut           bool   `json:"-"`
}
