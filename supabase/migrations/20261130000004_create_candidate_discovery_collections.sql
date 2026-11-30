-- +goose Up
CREATE TABLE candidate_company_follows (
    candidate_id UUID NOT NULL REFERENCES candidates(id) ON DELETE CASCADE,
    company_id   UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (candidate_id, company_id)
);

CREATE INDEX candidate_company_follows_company_idx ON candidate_company_follows (company_id);

CREATE TABLE candidate_saved_postings (
    candidate_id UUID NOT NULL REFERENCES candidates(id) ON DELETE CASCADE,
    posting_id   UUID NOT NULL REFERENCES job_postings(id) ON DELETE CASCADE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (candidate_id, posting_id)
);

CREATE INDEX candidate_saved_postings_posting_idx ON candidate_saved_postings (posting_id);

-- The backend uses the database owner connection and enforces candidate ownership.
ALTER TABLE candidate_company_follows ENABLE ROW LEVEL SECURITY;
ALTER TABLE candidate_saved_postings ENABLE ROW LEVEL SECURITY;

-- +goose Down
-- Manual rollback reference only; Supabase executes the entire migration file.
/*
DROP TABLE candidate_saved_postings;
DROP TABLE candidate_company_follows;
*/
