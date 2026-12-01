-- +goose Up
CREATE TABLE auth_oauth_identities (
    provider TEXT NOT NULL CHECK (provider IN ('google', 'github', 'linkedin')),
    subject TEXT NOT NULL CHECK (char_length(subject) BETWEEN 1 AND 255),
    candidate_id UUID NOT NULL REFERENCES candidates (id) ON DELETE CASCADE,
    linked_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (provider, subject),
    UNIQUE (candidate_id, provider)
);

CREATE TABLE auth_oauth_flows (
    token_hash TEXT PRIMARY KEY CHECK (char_length(token_hash) = 64),
    provider TEXT NOT NULL CHECK (provider IN ('google', 'github', 'linkedin')),
    purpose TEXT NOT NULL CHECK (purpose IN ('login', 'link', 'mfa')),
    code_verifier TEXT NOT NULL DEFAULT '',
    candidate_id UUID REFERENCES candidates (id) ON DELETE CASCADE,
    session_hash TEXT NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ NOT NULL,
    CHECK (
        (purpose = 'login' AND candidate_id IS NULL AND session_hash = '') OR
        (purpose = 'link' AND candidate_id IS NOT NULL AND char_length(session_hash) = 64) OR
        (purpose = 'mfa' AND candidate_id IS NOT NULL AND session_hash = '')
    )
);
CREATE INDEX auth_oauth_flows_expiration_idx ON auth_oauth_flows (expires_at);
ALTER TABLE auth_oauth_identities ENABLE ROW LEVEL SECURITY;
ALTER TABLE auth_oauth_flows ENABLE ROW LEVEL SECURITY;

-- +goose Down
-- Manual rollback reference only; Supabase executes the entire migration file.
/*
DROP TABLE auth_oauth_flows, auth_oauth_identities;
*/
