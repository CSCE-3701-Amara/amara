-- +goose Up
ALTER TABLE job_postings
    ADD COLUMN archived_by_company_ban BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN keep_published_after_expiry BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE applications
    ADD COLUMN company_ban_suspended_at TIMESTAMPTZ;

ALTER TABLE pipeline_executions
    DROP CONSTRAINT pipeline_executions_status_check,
    ADD CONSTRAINT pipeline_executions_status_check
        CHECK (status IN ('active', 'suspended', 'completed', 'rejected', 'withdrawn', 'cancelled'));

ALTER TABLE assessment_attempts
    ADD COLUMN company_ban_paused_at TIMESTAMPTZ;

ALTER TABLE interviews
    DROP CONSTRAINT interviews_status_check,
    ADD CONSTRAINT interviews_status_check
        CHECK (status IN ('pending_confirmation', 'confirmed', 'completed', 'cancelled', 'reschedule_required'));
