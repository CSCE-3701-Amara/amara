-- Older databases recorded the feedback migration while also executing its
-- former un-commented Down section. Restore the columns and constraints used
-- by candidate result queries without changing existing results.
ALTER TABLE application_assessments
    ADD COLUMN IF NOT EXISTS evaluation_status TEXT NOT NULL DEFAULT 'pending'
                                CHECK (evaluation_status IN ('pending', 'evaluated')),
    ADD COLUMN IF NOT EXISTS passed BOOLEAN,
    ADD COLUMN IF NOT EXISTS evaluated_at TIMESTAMP,
    ADD COLUMN IF NOT EXISTS result_disclosed_at TIMESTAMP,
    ADD COLUMN IF NOT EXISTS feedback_text TEXT,
    ADD COLUMN IF NOT EXISTS feedback_strengths JSONB NOT NULL DEFAULT '[]'::jsonb
                                      CHECK (jsonb_typeof(feedback_strengths) = 'array'),
    ADD COLUMN IF NOT EXISTS areas_for_improvement JSONB NOT NULL DEFAULT '[]'::jsonb
                                            CHECK (jsonb_typeof(areas_for_improvement) = 'array'),
    ADD COLUMN IF NOT EXISTS feedback_is_ai_generated BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS feedback_disclosed_at TIMESTAMP;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='application_assessments'::regclass AND conname='application_assessments_evaluation_state_check') THEN
        ALTER TABLE application_assessments ADD CONSTRAINT application_assessments_evaluation_state_check CHECK (
        (evaluation_status = 'pending' AND passed IS NULL AND evaluated_at IS NULL)
        OR (evaluation_status = 'evaluated' AND passed IS NOT NULL AND evaluated_at IS NOT NULL)
    );
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='application_assessments'::regclass AND conname='application_assessments_result_disclosure_check') THEN
        ALTER TABLE application_assessments ADD CONSTRAINT application_assessments_result_disclosure_check CHECK (
        result_disclosed_at IS NULL OR evaluation_status = 'evaluated'
    );
    END IF;
END
$$;

CREATE INDEX IF NOT EXISTS application_assessments_result_lookup_idx
    ON application_assessments (application_id, created_at, id)
    WHERE status IN ('submitted', 'completed');
