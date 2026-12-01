-- +goose Up
ALTER TABLE auth_company_registration_requests
    ADD COLUMN verification_source TEXT,
    ADD COLUMN verification_reference TEXT,
    ADD COLUMN requester_identity_verified BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN requester_identity_method TEXT;

ALTER TABLE auth_company_registration_review_events
    ADD COLUMN verification_source TEXT,
    ADD COLUMN verification_reference TEXT,
    ADD COLUMN requester_identity_verified BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN requester_identity_method TEXT;

-- +goose Down
-- Manual rollback reference only; Supabase executes the entire migration file.
/*
ALTER TABLE auth_company_registration_review_events
    DROP COLUMN requester_identity_method,
    DROP COLUMN requester_identity_verified,
    DROP COLUMN verification_reference,
    DROP COLUMN verification_source;
ALTER TABLE auth_company_registration_requests
    DROP COLUMN requester_identity_method,
    DROP COLUMN requester_identity_verified,
    DROP COLUMN verification_reference,
    DROP COLUMN verification_source;
*/
