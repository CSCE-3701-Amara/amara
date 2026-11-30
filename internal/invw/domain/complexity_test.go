package domain

import (
	"strings"
	"testing"
)

func TestEstimateTimeComplexity(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{"print(1)", "O(1)"},
		{"for x in xs:\n    print(x)", "O(n)"},
		{"for x in xs:\n    for y in xs:\n        print(x, y)", "O(n^2)"},
		{strings.Repeat("for x in xs: pass\n", 65), "Unknown"},
		{strings.Repeat("#", 65537), "Unknown"},
	} {
		if got := EstimateTimeComplexity("python", tc.source); got != tc.want {
			t.Errorf("estimate = %q, want %q", got, tc.want)
		}
	}
}
