-- +goose Up
CREATE TABLE auth_system_administrators (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    created_at  TIMESTAMP NOT NULL DEFAULT now(),
    disabled_at TIMESTAMP
);

ALTER TABLE auth_sessions
    DROP CONSTRAINT auth_sessions_account_type_check,
    ADD CONSTRAINT auth_sessions_account_type_check
        CHECK (account_type IN ('candidate', 'interviewer', 'company', 'system_admin'));
