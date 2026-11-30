package domain

// CodeGradingResult is the output of one completed sandbox test case.
type CodeGradingResult struct {
	Output             string
	Succeeded          bool
	RuntimeErrorStatus int
}
