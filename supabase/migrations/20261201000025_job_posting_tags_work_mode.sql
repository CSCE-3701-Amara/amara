-- +goose Up
ALTER TABLE job_postings
    ADD COLUMN work_mode TEXT CHECK (work_mode IN ('onsite', 'hybrid', 'remote')),
    ADD COLUMN tags TEXT[] NOT NULL DEFAULT '{}';

-- +goose Down
-- Manual rollback reference only; Supabase executes the entire migration file.
/*
ALTER TABLE job_postings
    DROP COLUMN tags,
    DROP COLUMN work_mode;
*/
