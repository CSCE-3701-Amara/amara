package domain

import "math"

// RuntimeMilliseconds converts elapsed sandbox seconds to the nearest millisecond.
func RuntimeMilliseconds(seconds float64) *int64 {
	ms := math.Round(seconds * 1000)
	if seconds < 0 || math.IsNaN(ms) || ms >= math.MaxInt64 {
		return nil
	}
	return new(int64(ms))
}
