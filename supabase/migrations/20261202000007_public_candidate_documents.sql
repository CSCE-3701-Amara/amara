-- +goose Up
ALTER TABLE auth_supporting_documents DROP CONSTRAINT supporting_document_visibility;
UPDATE auth_supporting_documents SET visibility='public' WHERE account_type='candidate';
ALTER TABLE auth_supporting_documents ADD CONSTRAINT supporting_document_visibility CHECK (
 (account_type='candidate' AND visibility='public')
 OR (account_type='company' AND visibility IN ('company_only','company_and_interviewers','public'))
 OR (account_type='interviewer' AND visibility='company_only')
);

-- Candidate uploads always become public, including inserts from older clients.
-- +goose StatementBegin
CREATE FUNCTION auth_make_candidate_documents_public() RETURNS trigger
LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
BEGIN
    IF NEW.account_type='candidate' THEN
        NEW.visibility='public';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER auth_candidate_documents_public
BEFORE INSERT OR UPDATE OF account_type,visibility ON auth_supporting_documents
FOR EACH ROW EXECUTE FUNCTION auth_make_candidate_documents_public();
