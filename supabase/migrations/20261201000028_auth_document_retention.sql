-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION auth_check_supporting_document_owner() RETURNS trigger
LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
BEGIN
    CASE NEW.account_type
        WHEN 'candidate' THEN
            PERFORM 1 FROM candidates WHERE id = NEW.account_id
              AND deleted_at IS NULL AND deactivated_at IS NULL FOR SHARE;
        WHEN 'company' THEN
            PERFORM 1 FROM companies WHERE id = NEW.account_id
              AND deleted_at IS NULL AND deactivated_at IS NULL FOR SHARE;
        WHEN 'interviewer' THEN
            PERFORM 1 FROM interviewers WHERE id = NEW.account_id
              AND deleted_at IS NULL AND deactivated_at IS NULL FOR SHARE;
        ELSE
            RAISE EXCEPTION 'invalid supporting document owner' USING ERRCODE = '23503';
    END CASE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'supporting document owner is unavailable' USING ERRCODE = '23503';
    END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER auth_supporting_documents_check_owner
BEFORE INSERT ON auth_supporting_documents
FOR EACH ROW EXECUTE FUNCTION auth_check_supporting_document_owner();

-- +goose StatementBegin
CREATE FUNCTION auth_purge_deleted_account_documents() RETURNS trigger
LANGUAGE plpgsql SET search_path FROM CURRENT AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF NEW.deleted_at IS NULL OR OLD.deleted_at IS NOT NULL THEN
            RETURN NULL;
        END IF;
    END IF;

    DELETE FROM auth_supporting_documents WHERE account_type = TG_ARGV[0] AND account_id = OLD.id;
    IF TG_ARGV[0] = 'candidate' THEN
        DELETE FROM auth_oauth_identities WHERE candidate_id = OLD.id;
        DELETE FROM auth_oauth_flows WHERE candidate_id = OLD.id;
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER auth_candidate_purge_documents
AFTER DELETE OR UPDATE OF deleted_at ON candidates
FOR EACH ROW EXECUTE FUNCTION auth_purge_deleted_account_documents('candidate');

CREATE TRIGGER auth_company_purge_documents
AFTER DELETE OR UPDATE OF deleted_at ON companies
FOR EACH ROW EXECUTE FUNCTION auth_purge_deleted_account_documents('company');

CREATE TRIGGER auth_interviewer_purge_documents
AFTER DELETE OR UPDATE OF deleted_at ON interviewers
FOR EACH ROW EXECUTE FUNCTION auth_purge_deleted_account_documents('interviewer');

DELETE FROM auth_supporting_documents d
WHERE (d.account_type = 'candidate' AND NOT EXISTS (
        SELECT 1 FROM candidates WHERE id = d.account_id AND deleted_at IS NULL
    ))
    OR (d.account_type = 'company' AND NOT EXISTS (
        SELECT 1 FROM companies WHERE id = d.account_id AND deleted_at IS NULL
    ))
    OR (d.account_type = 'interviewer' AND NOT EXISTS (
        SELECT 1 FROM interviewers WHERE id = d.account_id AND deleted_at IS NULL
    ));

-- +goose Down
-- Manual rollback reference only; Supabase executes the entire migration file.
/*
DROP TRIGGER auth_interviewer_purge_documents ON interviewers;
DROP TRIGGER auth_company_purge_documents ON companies;
DROP TRIGGER auth_candidate_purge_documents ON candidates;
DROP FUNCTION auth_purge_deleted_account_documents();
DROP TRIGGER auth_supporting_documents_check_owner ON auth_supporting_documents;
DROP FUNCTION auth_check_supporting_document_owner();
*/
