ALTER TABLE ana_ide_telemetry_consent ADD COLUMN integrity_pending BOOLEAN NOT NULL DEFAULT false;

CREATE INDEX ana_ide_telemetry_pending_idx ON ana_ide_telemetry_consent (attempt_id)
    WHERE integrity_pending;

CREATE TABLE ana_integrity_reviews (
    attempt_id UUID PRIMARY KEY REFERENCES ana_ide_telemetry_consent(attempt_id) ON DELETE CASCADE,
    score INTEGER NOT NULL CHECK (score BETWEEN 0 AND 100),
    evidence JSONB NOT NULL CHECK (jsonb_typeof(evidence) = 'array'),
    expires_at TIMESTAMPTZ NOT NULL,
    reviewed_at TIMESTAMPTZ
);

CREATE INDEX ana_integrity_reviews_expiry_idx ON ana_integrity_reviews (expires_at);

ALTER TABLE ana_integrity_reviews ENABLE ROW LEVEL SECURITY;
