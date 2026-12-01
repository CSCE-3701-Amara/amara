-- Google refresh tokens are stored encrypted by the application with AES-GCM.
CREATE TABLE interview_google_connections (
    account_id UUID NOT NULL,
    account_type TEXT NOT NULL CHECK (account_type IN ('company','interviewer')),
    google_email TEXT NOT NULL,
    encrypted_refresh_token TEXT NOT NULL,
    connected_at TIMESTAMPTZ NOT NULL DEFAULT statement_timestamp(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT statement_timestamp(),
    PRIMARY KEY (account_type, account_id)
);

CREATE TABLE interview_google_oauth_states (
    state_hash BYTEA PRIMARY KEY,
    account_id UUID NOT NULL,
    account_type TEXT NOT NULL CHECK (account_type IN ('company','interviewer')),
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT statement_timestamp()
);
CREATE INDEX interview_google_oauth_states_expiry_idx ON interview_google_oauth_states(expires_at);

ALTER TABLE interviews ADD COLUMN organizer_account_id UUID;
ALTER TABLE interviews ADD COLUMN organizer_account_type TEXT CHECK (organizer_account_type IN ('company','interviewer'));
ALTER TABLE interviews ADD COLUMN google_event_id TEXT;
ALTER TABLE interviews ADD COLUMN candidate_email TEXT;
ALTER TABLE interviews ADD COLUMN confirmed_at TIMESTAMPTZ;
ALTER TABLE interviewer_assignments ADD COLUMN interviewer_email TEXT;
UPDATE interviewer_assignments ia
SET interviewer_email = i.email
FROM interviewers i
WHERE ia.interviewer_id = i.id AND ia.interviewer_email IS NULL;

-- These tables contain encrypted OAuth credentials and account-bound CSRF state.
-- The backend connects with the database service credential; client-facing
-- Supabase roles receive no direct access.
ALTER TABLE interview_google_connections ENABLE ROW LEVEL SECURITY;
ALTER TABLE interview_google_oauth_states ENABLE ROW LEVEL SECURITY;
