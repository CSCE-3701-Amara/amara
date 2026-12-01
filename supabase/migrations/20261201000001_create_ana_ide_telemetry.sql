CREATE TABLE ana_ide_telemetry_consent (
    attempt_id UUID PRIMARY KEY REFERENCES assessment_attempts(id) ON DELETE CASCADE,
    notice_version INTEGER NOT NULL,
    opted_in_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE ana_ide_telemetry_events (
    attempt_id UUID NOT NULL REFERENCES ana_ide_telemetry_consent(attempt_id) ON DELETE CASCADE,
    event_id UUID NOT NULL,
    event_kind TEXT NOT NULL CHECK (event_kind IN ('keystroke', 'paste', 'focus_loss', 'focus_return')),
    occurred_at TIMESTAMPTZ NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    paste_size INTEGER,
    PRIMARY KEY (attempt_id, event_id),
    CHECK (CASE WHEN event_kind = 'paste' THEN
        paste_size IS NOT NULL AND paste_size BETWEEN 1 AND 65536
        ELSE paste_size IS NULL END)
);

CREATE INDEX ana_ide_telemetry_received_idx ON ana_ide_telemetry_events (received_at);
ALTER TABLE ana_ide_telemetry_consent ENABLE ROW LEVEL SECURITY;
ALTER TABLE ana_ide_telemetry_events ENABLE ROW LEVEL SECURITY;
