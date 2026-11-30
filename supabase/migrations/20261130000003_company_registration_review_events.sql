-- +goose Up
CREATE INDEX auth_company_registration_review_queue_idx
    ON auth_company_registration_requests (status, created_at, id);

CREATE TABLE auth_company_registration_review_events (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    request_id UUID NOT NULL REFERENCES auth_company_registration_requests(id),
    reviewer_id UUID NOT NULL,
    decision TEXT NOT NULL CHECK (decision IN ('approve', 'reject', 'request_more_info')),
    reason TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    notification_attempts INTEGER NOT NULL DEFAULT 0,
    notification_retry_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    notification_delivered_at TIMESTAMPTZ
);

CREATE INDEX auth_company_registration_review_events_request_idx
    ON auth_company_registration_review_events (request_id, id DESC);

CREATE INDEX auth_company_registration_review_events_delivery_idx
    ON auth_company_registration_review_events (notification_retry_at, id)
    WHERE notification_delivered_at IS NULL;

-- +goose Down
-- Manual rollback reference only; Supabase executes the entire migration file.
/*
DROP TABLE auth_company_registration_review_events;
DROP INDEX auth_company_registration_review_queue_idx;
*/
