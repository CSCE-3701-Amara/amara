-- +goose Up
ALTER TABLE assessment_attempts
    ADD COLUMN code_partial_evidence JSONB NOT NULL DEFAULT '[]'::jsonb
        CHECK (jsonb_typeof(code_partial_evidence) = 'array');

-- +goose Down
-- Manual rollback reference only; Supabase executes the entire migration file.
/*
ALTER TABLE assessment_attempts DROP COLUMN code_partial_evidence;
*/
