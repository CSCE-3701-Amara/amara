-- The original question-bank migration may already be installed in shared
-- environments. Reapply the private-table safeguards as an idempotent forward
-- migration so existing databases receive the same protection as fresh ones.
ALTER TABLE question_bank_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE question_bank_revisions ENABLE ROW LEVEL SECURITY;
ALTER TABLE assessment_review_assignments ENABLE ROW LEVEL SECURITY;

REVOKE ALL PRIVILEGES ON TABLE
    question_bank_items,
    question_bank_revisions,
    assessment_review_assignments
FROM PUBLIC;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'anon') THEN
        EXECUTE 'REVOKE ALL PRIVILEGES ON TABLE question_bank_items, question_bank_revisions, assessment_review_assignments FROM anon';
    END IF;
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'authenticated') THEN
        EXECUTE 'REVOKE ALL PRIVILEGES ON TABLE question_bank_items, question_bank_revisions, assessment_review_assignments FROM authenticated';
    END IF;
END
$$;
