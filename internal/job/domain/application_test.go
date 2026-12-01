package domain

import (
	"testing"
	"time"
)

func TestFailedExperienceCriteria(t *testing.T) {
	zero, two, three, four := int32(0), int32(2), int32(3), int32(4)
	for _, tc := range []struct {
		name           string
		minimum, years *int32
		wantFailed     bool
	}{
		{"no minimum", nil, nil, false},
		{"zero minimum", &zero, nil, false},
		{"missing experience", &three, nil, true},
		{"below minimum", &three, &two, true},
		{"at minimum", &three, &three, false},
		{"above minimum", &three, &four, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if failed := FailedExperienceCriteria(tc.minimum, tc.years); (len(failed) != 0) != tc.wantFailed {
				t.Fatalf("failed screening criteria = %v, want failure %t", failed, tc.wantFailed)
			}
		})
	}
}

func TestApplicationCapReached(t *testing.T) {
	limit := int32(3)
	for _, tc := range []struct {
		name     string
		max      *int32
		accepted int64
		want     bool
	}{
		{"unlimited", nil, 900, false}, {"below", &limit, 2, false}, {"at cap", &limit, 3, true}, {"above cap", &limit, 4, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ApplicationCapReached(tc.max, tc.accepted); got != tc.want {
				t.Fatalf("ApplicationCapReached()=%v, want %v", got, tc.want)
			}
		})
	}
}
func TestApplicationIsOpen(t *testing.T) {
	now := time.Date(2026, 11, 6, 12, 0, 0, 0, time.UTC)
	before, after := now.Add(-time.Minute), now.Add(time.Minute)
	for _, tc := range []struct {
		name, status      string
		opening, deadline *time.Time
		want              bool
	}{
		{"no bounds", PostingPublished, nil, nil, true}, {"draft", PostingDraft, nil, nil, false},
		{"not opened", PostingPublished, &after, nil, false}, {"opens now", PostingPublished, &now, nil, true},
		{"deadline passed", PostingPublished, nil, &before, false}, {"deadline now", PostingPublished, nil, &now, false},
		{"deadline future", PostingPublished, nil, &after, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ApplicationIsOpen(tc.status, tc.opening, tc.deadline, now); got != tc.want {
				t.Fatalf("ApplicationIsOpen()=%v, want %v", got, tc.want)
			}
		})
	}
}
