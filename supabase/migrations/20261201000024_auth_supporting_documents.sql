-- +goose Up
CREATE TABLE auth_supporting_documents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id UUID NOT NULL,
    account_type TEXT NOT NULL CHECK (account_type IN ('candidate', 'company', 'interviewer')),
    filename TEXT NOT NULL CHECK (char_length(filename) BETWEEN 1 AND 255),
    media_type TEXT NOT NULL CHECK (media_type IN ('application/pdf', 'application/vnd.openxmlformats-officedocument.wordprocessingml.document')),
    size_bytes BIGINT NOT NULL CHECK (size_bytes BETWEEN 1 AND 10485760),
    checksum_sha256 BYTEA NOT NULL CHECK (octet_length(checksum_sha256) = 32),
    content BYTEA NOT NULL,
    uploaded_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (octet_length(content) = size_bytes)
);

CREATE INDEX auth_supporting_documents_owner_idx
    ON auth_supporting_documents (account_type, account_id, uploaded_at DESC, id);
ALTER TABLE auth_supporting_documents ENABLE ROW LEVEL SECURITY;

-- +goose Down
-- Manual rollback reference only; Supabase executes the entire migration file.
/*
DROP TABLE auth_supporting_documents;
*/
