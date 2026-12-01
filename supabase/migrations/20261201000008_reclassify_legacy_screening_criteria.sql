-- +goose Up
-- Preserve the text for manual review without presenting it as an admission rule.
UPDATE job_posting_requirements
SET requirement_type = 'nice_to_have'
WHERE requirement_type = 'must_have';
