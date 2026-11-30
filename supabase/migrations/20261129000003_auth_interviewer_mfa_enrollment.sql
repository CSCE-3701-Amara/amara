-- +goose Up
CREATE TABLE auth_interviewer_mfa_email_challenges (
    interviewer_id UUID PRIMARY KEY REFERENCES interviewers(id) ON DELETE CASCADE,
    code_mac BYTEA NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    resend_at TIMESTAMPTZ NOT NULL,
    attempts_left INTEGER NOT NULL CHECK (attempts_left BETWEEN 0 AND 5)
);

CREATE TABLE auth_interviewer_mfa_enrollments (
    interviewer_id UUID PRIMARY KEY REFERENCES interviewers(id) ON DELETE CASCADE,
    token_digest BYTEA NOT NULL UNIQUE CHECK (octet_length(token_digest) = 32),
    password_digest BYTEA NOT NULL CHECK (octet_length(password_digest) = 32),
    expires_at TIMESTAMPTZ NOT NULL,
    attempts_left INTEGER NOT NULL DEFAULT 5 CHECK (attempts_left BETWEEN 0 AND 5)
);
