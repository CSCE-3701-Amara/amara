package domain

import "math"

// SandboxResult describes one execution of a candidate program with one input.
type SandboxResult struct {
	Stdout    string `json:"stdout"`
	Succeeded bool   `json:"succeeded"`
	RuntimeMs *int64 `json:"runtimeMs"`
}

// RuntimeMilliseconds converts elapsed sandbox seconds to the nearest millisecond.
func RuntimeMilliseconds(seconds float64) *int64 {
	ms := math.Round(seconds * 1000)
	if seconds < 0 || math.IsNaN(ms) || ms >= math.MaxInt64 {
		return nil
	}
	return new(int64(ms))
}
