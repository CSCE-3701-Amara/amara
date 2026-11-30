package domain

type CodeExecutionResult struct {
	Stdout          string
	Succeeded       bool
	PeakMemoryBytes *int64
}
