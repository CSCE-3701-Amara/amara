-- +goose Up
CREATE TABLE assessment_recordings (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 attempt_id UUID NOT NULL REFERENCES assessment_attempts(id),
 question_id UUID NOT NULL,
 content_type TEXT NOT NULL,
 content BYTEA NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 UNIQUE(attempt_id,question_id)
);
ALTER TABLE assessment_recordings ENABLE ROW LEVEL SECURITY;
-- +goose Down
/* DROP TABLE assessment_recordings; */
