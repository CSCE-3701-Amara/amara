-- +goose Up
-- Work location is selected independently from employment hours.
INSERT INTO job_posting_taxonomy_values(kind,code,label)
VALUES ('job-types','full-time','Full-time'), ('job-types','part-time','Part-time')
ON CONFLICT (kind,code) DO UPDATE SET label=EXCLUDED.label,retired_at=NULL;

UPDATE job_posting_taxonomy_values SET retired_at=COALESCE(retired_at,now())
WHERE kind='job-types' AND code IN
 ('on-site full-time','on-site part-time','remote full-time','remote part-time');
