package domain

import (
	"testing"
	"time"
)

func TestEvaluateIntegrity(t *testing.T) {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	at := func(kind string, seconds int) IDEEvent {
		return IDEEvent{Kind: kind, OccurredAt: start.Add(time.Duration(seconds) * time.Second)}
	}
	paste := func(size, seconds int) IDEEvent {
		event := at("paste", seconds)
		event.PasteSize = &size
		return event
	}
	first := []IDEEvent{at("focus_loss", 0), at("focus_return", 9), paste(1500, 15)}
	second := []IDEEvent{at("focus_loss", 30), at("focus_return", 38), paste(250, 42)}
	for _, tc := range []struct {
		name            string
		events          []IDEEvent
		score, evidence int
	}{
		{"focus only", first[:2], 0, 0},
		{"paste only capped", []IDEEvent{paste(65536, 15)}, 60, 0},
		{"brief focus", []IDEEvent{at("focus_loss", 0), at("focus_return", 2), paste(1500, 15)}, 60, 0},
		{"unrelated focus", []IDEEvent{at("focus_loss", 0), at("focus_return", 9), paste(1500, 40)}, 60, 0},
		{"one episode stays at threshold", first, 70, 0},
		{"multiple pastes in one episode", append(append([]IDEEvent{}, first...), paste(250, 21)), 70, 0},
		{"two corroborated episodes", append(append([]IDEEvent{}, second...), first...), 80, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			risk := EvaluateIntegrity(tc.events)
			if risk.Score != tc.score || len(risk.Evidence) != tc.evidence {
				t.Fatalf("risk = %+v, want score %d and %d evidence items", risk, tc.score, tc.evidence)
			}
		})
	}
}
