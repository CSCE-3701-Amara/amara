-- +goose Up
-- +goose StatementBegin
CREATE TABLE notifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_type TEXT NOT NULL CHECK (account_type IN ('candidate', 'company', 'interviewer')),
    account_id UUID NOT NULL,
    event_key TEXT NOT NULL UNIQUE,
    event_type TEXT NOT NULL,
    title TEXT NOT NULL,
    body TEXT NOT NULL,
    action_url TEXT,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(metadata) = 'object'),
    resource_id UUID,
    source_revision TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT statement_timestamp(),
    read_at TIMESTAMPTZ,
    voided_at TIMESTAMPTZ,
    email_to TEXT,
    email_subject TEXT,
    email_status TEXT NOT NULL DEFAULT 'skipped'
        CHECK (email_status IN ('pending', 'sending', 'sent', 'failed', 'skipped')),
    email_attempts SMALLINT NOT NULL DEFAULT 0 CHECK (email_attempts BETWEEN 0 AND 3),
    email_next_attempt_at TIMESTAMPTZ,
    email_claimed_at TIMESTAMPTZ,
    email_sent_at TIMESTAMPTZ,
    email_last_error TEXT,
    CHECK ((email_status = 'skipped' AND (email_to IS NULL OR voided_at IS NOT NULL))
        OR (email_status <> 'skipped' AND email_to IS NOT NULL)),
    CHECK ((email_status = 'sending') = (email_claimed_at IS NOT NULL))
);

CREATE INDEX notifications_account_timeline_idx
    ON notifications (account_type, account_id, created_at DESC, id DESC)
    WHERE voided_at IS NULL;
CREATE INDEX notifications_account_unread_idx
    ON notifications (account_type, account_id, created_at DESC)
    WHERE read_at IS NULL AND voided_at IS NULL;
CREATE INDEX notifications_email_delivery_idx
    ON notifications (email_next_attempt_at, created_at)
    WHERE email_status IN ('pending', 'sending');
CREATE INDEX notifications_resource_revision_idx
    ON notifications (event_type, resource_id, source_revision)
    WHERE voided_at IS NULL;
-- +goose StatementEnd

-- +goose Down
-- Manual rollback reference only; Supabase executes the entire migration file.
/*
DROP TABLE notifications;
*/
