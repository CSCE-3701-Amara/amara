-- Keep the original requester on the AI job so completion can notify the
-- company or assigned interviewer who asked for the review.
ALTER TABLE public.assessment_ai_review_jobs
    ADD COLUMN IF NOT EXISTS requested_by_account_type TEXT,
    ADD COLUMN IF NOT EXISTS requested_by_account_id UUID;

-- Existing jobs predate requester tracking. Their company owns the review,
-- which is the safest account to notify when one of them completes.
UPDATE public.assessment_ai_review_jobs
SET requested_by_account_type = 'company',
    requested_by_account_id = company_id
WHERE requested_by_account_type IS NULL OR requested_by_account_id IS NULL;

ALTER TABLE public.assessment_ai_review_jobs
    ALTER COLUMN requested_by_account_type SET NOT NULL,
    ALTER COLUMN requested_by_account_id SET NOT NULL;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'assessment_ai_review_jobs_requester_type_check'
          AND conrelid = 'public.assessment_ai_review_jobs'::regclass
    ) THEN
        ALTER TABLE public.assessment_ai_review_jobs
            ADD CONSTRAINT assessment_ai_review_jobs_requester_type_check
            CHECK (requested_by_account_type IN ('company', 'interviewer'));
    END IF;
END
$$;

-- Reviewer observations and candidate feedback remain backend-only. The new
-- requester fields do not make the table available through the Supabase API.
ALTER TABLE public.assessment_ai_review_jobs ENABLE ROW LEVEL SECURITY;
REVOKE ALL PRIVILEGES ON TABLE public.assessment_ai_review_jobs FROM PUBLIC;
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'anon') THEN
        EXECUTE 'REVOKE ALL PRIVILEGES ON TABLE public.assessment_ai_review_jobs FROM anon';
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'authenticated') THEN
        EXECUTE 'REVOKE ALL PRIVILEGES ON TABLE public.assessment_ai_review_jobs FROM authenticated';
    END IF;
END
$$;
