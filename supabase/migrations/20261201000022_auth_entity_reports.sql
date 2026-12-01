-- +goose Up
CREATE TABLE auth_entity_reports (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    reporter_account_id UUID NOT NULL,
    reporter_account_type TEXT NOT NULL CHECK (reporter_account_type IN ('candidate', 'company')),
    target_account_id UUID NOT NULL,
    target_account_type TEXT NOT NULL CHECK (target_account_type IN ('candidate', 'company')),
    reason TEXT NOT NULL CHECK (char_length(btrim(reason)) BETWEEN 10 AND 4000),
    evidence_url TEXT,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'in_review', 'resolved', 'dismissed')),
    resolution_notes TEXT,
    reviewer_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (reporter_account_type <> target_account_type),
    CHECK (char_length(coalesce(evidence_url, '')) <= 2000),
    CHECK (char_length(coalesce(resolution_notes, '')) <= 2000)
);

CREATE INDEX auth_entity_reports_queue_idx ON auth_entity_reports (status, created_at, id);
CREATE INDEX auth_entity_reports_target_idx ON auth_entity_reports (target_account_type, target_account_id, created_at DESC);
ALTER TABLE auth_entity_reports ENABLE ROW LEVEL SECURITY;

-- +goose Down
-- Manual rollback reference only; Supabase executes the entire migration file.
/*
DROP TABLE auth_entity_reports;
*/
