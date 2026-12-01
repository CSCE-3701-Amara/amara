-- +goose Up
ALTER TABLE job_postings
    ADD COLUMN minimum_years_of_experience INTEGER
    CHECK (minimum_years_of_experience >= 0);

ALTER TABLE applications
    ADD COLUMN failed_screening_criteria TEXT[] NOT NULL DEFAULT '{}';
