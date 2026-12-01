-- Resolve tables through the active search_path, matching the original migration
-- and keeping isolated integration schemas independent of public.
-- 20261201000021 was recorded by Supabase after its Goose-style Down section
-- had also run as SQL, removing the AI review tables and consent columns.
-- Keep this repair idempotent so fresh databases (where migration 21 is now
-- correct) and the already-migrated development database both converge.

ALTER TABLE assessment_attempts
    ADD COLUMN IF NOT EXISTS ai_assistance_consent_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS ai_assistance_consent_version TEXT;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'assessment_attempts_ai_consent_pair_check'
          AND conrelid = 'assessment_attempts'::regclass
    ) THEN
        ALTER TABLE assessment_attempts
            ADD CONSTRAINT assessment_attempts_ai_consent_pair_check CHECK (
                (ai_assistance_consent_at IS NULL) = (ai_assistance_consent_version IS NULL)
            );
    END IF;
END
$$;

CREATE TABLE IF NOT EXISTS assessment_ai_review_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    attempt_id UUID NOT NULL REFERENCES assessment_attempts(id) ON DELETE CASCADE,
    question_id UUID NOT NULL,
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'queued'
        CHECK (status IN ('queued', 'processing', 'completed', 'failed')),
    attempt_count INTEGER NOT NULL DEFAULT 0 CHECK (attempt_count BETWEEN 0 AND 3),
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT statement_timestamp(),
    lease_until TIMESTAMPTZ,
    observations JSONB NOT NULL DEFAULT '[]'::jsonb
        CHECK (jsonb_typeof(observations) = 'array'),
    candidate_feedback_draft TEXT NOT NULL DEFAULT ''
        CHECK (length(candidate_feedback_draft) <= 5000),
    last_error_code TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT statement_timestamp(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT statement_timestamp(),
    completed_at TIMESTAMPTZ,
    UNIQUE (attempt_id, question_id),
    CHECK ((status = 'processing') = (lease_until IS NOT NULL)),
    CHECK ((status = 'completed') = (completed_at IS NOT NULL))
);

CREATE INDEX IF NOT EXISTS assessment_ai_review_jobs_queue_idx
    ON assessment_ai_review_jobs (next_attempt_at, created_at)
    WHERE status IN ('queued', 'processing');
CREATE INDEX IF NOT EXISTS assessment_ai_review_jobs_company_idx
    ON assessment_ai_review_jobs (company_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS assessment_ai_feedback_drafts (
    attempt_id UUID PRIMARY KEY REFERENCES assessment_attempts(id) ON DELETE CASCADE,
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    candidate_feedback_draft TEXT NOT NULL DEFAULT ''
        CHECK (length(candidate_feedback_draft) <= 5000),
    source_job_ids UUID[] NOT NULL DEFAULT '{}',
    human_edited_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT statement_timestamp(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT statement_timestamp()
);

ALTER TABLE assessment_ai_review_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE assessment_ai_feedback_drafts ENABLE ROW LEVEL SECURITY;
REVOKE ALL PRIVILEGES ON TABLE assessment_ai_review_jobs, assessment_ai_feedback_drafts FROM PUBLIC;
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'anon') THEN
        EXECUTE 'REVOKE ALL PRIVILEGES ON TABLE assessment_ai_review_jobs, assessment_ai_feedback_drafts FROM anon';
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'authenticated') THEN
        EXECUTE 'REVOKE ALL PRIVILEGES ON TABLE assessment_ai_review_jobs, assessment_ai_feedback_drafts FROM authenticated';
    END IF;
END
$$;
