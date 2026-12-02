-- Run with psql against a dedicated test database after all migrations. Fixtures and changes are rolled back.
\set ON_ERROR_STOP on
BEGIN;

CREATE FUNCTION pg_temp.expect_schema_failure(statement TEXT, expected_state TEXT)
RETURNS VOID LANGUAGE plpgsql AS $$
DECLARE actual_state TEXT;
BEGIN
    BEGIN
        EXECUTE statement;
    EXCEPTION WHEN OTHERS THEN
        GET STACKED DIAGNOSTICS actual_state = RETURNED_SQLSTATE;
        IF actual_state = expected_state THEN RETURN; END IF;
        RAISE;
    END;
    RAISE EXCEPTION 'Expected SQLSTATE % for %', expected_state, statement;
END;
$$;

-- The deployed account model uses companies, candidates, and interviewers;
-- it does not contain the former users/roles/tenant compatibility tables.
INSERT INTO companies(id,email,password_hash,salt,legal_name)
VALUES(md5('schema-test:company')::uuid,'schema-company@example.test','','','Company');
INSERT INTO candidates(id,name,email,password_hash,salt,created_at)
VALUES(md5('schema-test:candidate-a')::uuid,'Candidate A','schema-a@example.test','','',now()),
      (md5('schema-test:candidate-b')::uuid,'Candidate B','schema-b@example.test','','',now());
INSERT INTO job_postings(id,company_id,title)
VALUES(md5('schema-test:posting-a')::uuid,md5('schema-test:company')::uuid,'Role A'),
      (md5('schema-test:posting-b')::uuid,md5('schema-test:company')::uuid,'Role B');

-- Multiple candidates can apply to one posting, and a candidate can apply to
-- multiple postings. Only the same candidate/posting pair is unique.
INSERT INTO applications(id,posting_id,cand_id)
VALUES(md5('schema-test:application-a')::uuid,md5('schema-test:posting-a')::uuid,md5('schema-test:candidate-a')::uuid),
      (md5('schema-test:application-b')::uuid,md5('schema-test:posting-a')::uuid,md5('schema-test:candidate-b')::uuid),
      (md5('schema-test:application-c')::uuid,md5('schema-test:posting-b')::uuid,md5('schema-test:candidate-a')::uuid);
SELECT pg_temp.expect_schema_failure($q$
 INSERT INTO applications(id,posting_id,cand_id)
 VALUES(md5('schema-test:duplicate')::uuid,md5('schema-test:posting-a')::uuid,md5('schema-test:candidate-a')::uuid)
$q$,'23505');
SELECT pg_temp.expect_schema_failure($q$
 INSERT INTO job_postings(id,company_id,title)
 VALUES(md5('schema-test:orphan')::uuid,md5('schema-test:missing-company')::uuid,'Orphan')
$q$,'23503');

INSERT INTO application_assessments(application_id,assessment_id,status)
VALUES(md5('schema-test:application-a')::uuid,md5('schema-test:assessment')::uuid,'submitted');
SELECT pg_temp.expect_schema_failure($q$
 UPDATE application_assessments SET evaluation_status='evaluated'
 WHERE application_id=md5('schema-test:application-a')::uuid
$q$,'23514');
SELECT pg_temp.expect_schema_failure($q$
 UPDATE application_assessments SET result_disclosed_at=now()
 WHERE application_id=md5('schema-test:application-a')::uuid
$q$,'23514');
SELECT pg_temp.expect_schema_failure($q$
 UPDATE application_assessments SET feedback_strengths='{}'::jsonb
 WHERE application_id=md5('schema-test:application-a')::uuid
$q$,'23514');
UPDATE application_assessments SET evaluation_status='evaluated',passed=true,
 evaluated_at=now(),result_disclosed_at=now(),feedback_text='Human approved feedback',feedback_disclosed_at=now()
WHERE application_id=md5('schema-test:application-a')::uuid;

INSERT INTO auth_entity_reports(reporter_account_id,reporter_account_type,target_account_id,target_account_type,reason)
VALUES(md5('schema-test:candidate-a')::uuid,'candidate',md5('schema-test:company')::uuid,'company','A detailed report reason');
SELECT pg_temp.expect_schema_failure($q$
 INSERT INTO auth_entity_reports(reporter_account_id,reporter_account_type,target_account_id,target_account_type,reason)
 VALUES(md5('schema-test:candidate-a')::uuid,'candidate',md5('schema-test:candidate-b')::uuid,'candidate','A detailed report reason')
$q$,'23514');
SELECT pg_temp.expect_schema_failure($q$
 INSERT INTO auth_entity_reports(reporter_account_id,reporter_account_type,target_account_id,target_account_type,reason)
 VALUES(md5('schema-test:candidate-a')::uuid,'candidate',md5('schema-test:company')::uuid,'company','short')
$q$,'23514');

DO $$
BEGIN
 IF EXISTS(SELECT 1 FROM pg_class WHERE oid=ANY(ARRAY[
   'auth_entity_reports'::regclass,'assessment_ai_review_jobs'::regclass,'assessment_ai_feedback_drafts'::regclass
 ]) AND NOT relrowsecurity) THEN
  RAISE EXCEPTION 'Private review/report tables must enable row level security';
 END IF;
END
$$;

ROLLBACK;
\echo 'PASS: current schema constraints and workflow fixtures; all test changes rolled back.'
