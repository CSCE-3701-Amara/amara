-- +goose Up
CREATE TABLE auth_managed_credential_challenges (
    account_type TEXT NOT NULL CHECK (account_type IN ('candidate', 'interviewer', 'company')),
    account_id UUID NOT NULL,
    purpose TEXT NOT NULL CHECK (purpose IN ('activate', 'reset')),
    code_digest BYTEA NOT NULL UNIQUE CHECK (octet_length(code_digest) = 32),
    expires_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (account_type, account_id)
);

CREATE TABLE auth_system_admin_email_mfa (
    admin_id UUID PRIMARY KEY REFERENCES auth_system_administrators(id) ON DELETE CASCADE,
    code_mac BYTEA NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    resend_at TIMESTAMPTZ NOT NULL,
    attempts_left INTEGER NOT NULL CHECK (attempts_left BETWEEN 0 AND 5)
);
