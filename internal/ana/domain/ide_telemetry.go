package domain

import (
	"regexp"
	"time"
)

const (
	TelemetryNoticeVersion = 2
	MaxTelemetryBatch      = 32
)

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func IsTelemetryID(value string) bool {
	return uuidPattern.MatchString(value)
}

// IDEEvent describes interactions without retaining key values or clipboard contents.
type IDEEvent struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	OccurredAt time.Time `json:"occurredAt"`
	PasteSize  *int      `json:"pasteSize,omitempty"`
}

func (e IDEEvent) IsValid() bool {
	if !IsTelemetryID(e.ID) || e.OccurredAt.IsZero() {
		return false
	}
	switch e.Kind {
	case "keystroke", "focus_loss", "focus_return":
		return e.PasteSize == nil
	case "paste":
		return e.PasteSize != nil && *e.PasteSize >= 1 && *e.PasteSize <= 65536
	default:
		return false
	}
}
