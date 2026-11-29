-- +goose Up
CREATE TABLE auth_system_administrators (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email       TEXT NOT NULL,
    password_hash BYTEA NOT NULL,
    salt        BYTEA NOT NULL,
    created_at  TIMESTAMP NOT NULL DEFAULT now(),
    disabled_at TIMESTAMP
);

CREATE UNIQUE INDEX auth_system_administrators_email_idx ON auth_system_administrators (lower(email));

ALTER TABLE auth_sessions
    DROP CONSTRAINT auth_sessions_account_type_check,
    ADD CONSTRAINT auth_sessions_account_type_check
        CHECK (account_type IN ('candidate', 'interviewer', 'company', 'system_admin'));
