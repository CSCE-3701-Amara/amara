-- Company accounts act as the hiring manager in the employer workspace.
ALTER TABLE interviewer_assignments
    DROP CONSTRAINT interviewer_assignments_interviewer_id_fkey,
    ADD COLUMN company_id UUID REFERENCES companies(id),
    ADD COLUMN staff_interviewer_id UUID GENERATED ALWAYS AS (
        CASE WHEN company_id IS NULL THEN interviewer_id END
    ) STORED REFERENCES interviewers(id),
    ADD CONSTRAINT interviewer_assignments_company_identity
        CHECK (company_id IS NULL OR company_id = interviewer_id);

CREATE TABLE interview_booking_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    interview_id UUID NOT NULL REFERENCES interviews(id),
    candidate_id UUID NOT NULL REFERENCES candidates(id),
    start_at TIMESTAMPTZ NOT NULL,
    end_at TIMESTAMPTZ NOT NULL CHECK (end_at > start_at),
    organizer_account_id UUID NOT NULL,
    organizer_account_type TEXT NOT NULL CHECK (organizer_account_type IN ('company','interviewer')),
    attempt_count INTEGER NOT NULL DEFAULT 0 CHECK (attempt_count BETWEEN 0 AND 4),
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT statement_timestamp(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT statement_timestamp(),
    finished_at TIMESTAMPTZ,
    outcome TEXT CHECK (outcome IN ('confirmed','choose_another_slot','cancelled')),
    CHECK ((finished_at IS NULL) = (outcome IS NULL))
);
CREATE UNIQUE INDEX interview_booking_requests_open_idx
    ON interview_booking_requests(interview_id) WHERE finished_at IS NULL;
CREATE INDEX interview_booking_requests_due_idx
    ON interview_booking_requests(next_attempt_at) WHERE finished_at IS NULL;
CREATE INDEX interview_booking_requests_recent_idx
    ON interview_booking_requests(interview_id, created_at DESC);
ALTER TABLE interview_booking_requests ENABLE ROW LEVEL SECURITY;
