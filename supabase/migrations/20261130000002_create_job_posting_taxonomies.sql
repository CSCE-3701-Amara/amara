-- +goose Up
CREATE TABLE job_posting_taxonomy_values (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    kind TEXT NOT NULL CHECK (kind IN ('job-grades', 'job-types')),
    code TEXT NOT NULL CHECK (char_length(code) BETWEEN 1 AND 128 AND code = lower(btrim(code))),
    label TEXT NOT NULL CHECK (char_length(btrim(label)) BETWEEN 1 AND 128),
    retired_at TIMESTAMPTZ,
    UNIQUE (kind, code)
);

INSERT INTO job_posting_taxonomy_values (kind, code, label) VALUES
    ('job-grades', 'junior', 'Junior'),
    ('job-grades', 'mid-level', 'Mid-level'),
    ('job-grades', 'senior', 'Senior'),
    ('job-types', 'on-site full-time', 'On-site full-time'),
    ('job-types', 'on-site part-time', 'On-site part-time'),
    ('job-types', 'remote full-time', 'Remote full-time'),
    ('job-types', 'remote part-time', 'Remote part-time');

-- Preserve the original posting values and allow historical choices to be
-- selected where their values are valid catalog codes.
INSERT INTO job_posting_taxonomy_values (kind, code, label)
SELECT kind, lower(label), min(label)
FROM (
    SELECT 'job-grades' AS kind, btrim(seniority_level) AS label FROM job_postings
    UNION ALL
    SELECT 'job-types', btrim(employment_type) FROM job_postings
) AS historical
WHERE char_length(label) BETWEEN 1 AND 128
GROUP BY kind, lower(label)
ON CONFLICT (kind, code) DO NOTHING;
