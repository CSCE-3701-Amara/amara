package domain

import (
	"slices"
	"time"
)

const IntegrityReviewThreshold = 70

type IntegrityRisk struct {
	Score    int                 `json:"score"`
	Evidence []IntegrityEvidence `json:"evidence"`
}

type IntegrityEvidence struct {
	OccurredAt time.Time `json:"occurredAt"`
	Kind       string    `json:"kind"`
	PasteSize  *int      `json:"pasteSize,omitempty"`
}

// EvaluateIntegrity uses only metadata from a single assessment attempt.
// A focus episode contributes when a large paste follows the return to the IDE.
func EvaluateIntegrity(events []IDEEvent) IntegrityRisk {
	events = slices.Clone(events)
	slices.SortStableFunc(events, func(a, b IDEEvent) int {
		return a.OccurredAt.Compare(b.OccurredAt)
	})
	var pastePoints, focusPoints int
	var lostAt, returnedAt time.Time
	var countedEpisode bool
	evidence := []IntegrityEvidence{}
	for _, event := range events {
		switch event.Kind {
		case "focus_loss":
			if lostAt.IsZero() || !returnedAt.IsZero() {
				lostAt, returnedAt = event.OccurredAt, time.Time{}
				countedEpisode = false
			}
		case "focus_return":
			if !lostAt.IsZero() && returnedAt.IsZero() {
				returnedAt = event.OccurredAt
			}
		case "paste":
			if event.PasteSize == nil || *event.PasteSize < 250 {
				continue
			}
			addsPastePoints := pastePoints < 60
			addsFocusPoints := focusPoints < 40 && !countedEpisode && !returnedAt.IsZero() &&
				returnedAt.Sub(lostAt) >= 5*time.Second && event.OccurredAt.Sub(returnedAt) <= 30*time.Second
			if addsPastePoints || addsFocusPoints {
				evidence = append(evidence, IntegrityEvidence{
					OccurredAt: event.OccurredAt, Kind: event.Kind, PasteSize: event.PasteSize,
				})
			}
			pastePoints = min(60, pastePoints+10*(*event.PasteSize/250))
			if addsFocusPoints {
				focusPoints += 10
				countedEpisode = true
				evidence = append(evidence, IntegrityEvidence{OccurredAt: lostAt, Kind: "focus_loss"})
			}
		}
	}
	score := pastePoints + focusPoints
	if score <= IntegrityReviewThreshold {
		evidence = []IntegrityEvidence{}
	}
	return IntegrityRisk{Score: score, Evidence: evidence}
}
