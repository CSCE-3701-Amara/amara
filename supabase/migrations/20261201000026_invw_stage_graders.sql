-- +goose Up
CREATE TABLE assessment_stage_graders (
    stage_id UUID NOT NULL REFERENCES pipeline_stages(id) ON DELETE CASCADE,
    interviewer_id UUID NOT NULL REFERENCES interviewers(id) ON DELETE CASCADE,
    assigned_by_company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    assigned_at TIMESTAMPTZ NOT NULL DEFAULT statement_timestamp(),
    PRIMARY KEY (stage_id, interviewer_id)
);

CREATE INDEX assessment_stage_graders_interviewer_idx
    ON assessment_stage_graders (interviewer_id, stage_id);

CREATE TABLE assessment_question_review_assignments (
    attempt_id UUID NOT NULL REFERENCES assessment_attempts(id) ON DELETE CASCADE,
    question_id UUID NOT NULL,
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    interviewer_id UUID REFERENCES interviewers(id) ON DELETE CASCADE,
    assigned_by_company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    assigned_at TIMESTAMPTZ NOT NULL DEFAULT statement_timestamp(),
    PRIMARY KEY (attempt_id, question_id)
);

CREATE INDEX assessment_question_review_assignments_interviewer_idx
    ON assessment_question_review_assignments (company_id, interviewer_id, attempt_id);

CREATE TABLE assessment_question_review_results (
    attempt_id UUID NOT NULL REFERENCES assessment_attempts(id) ON DELETE CASCADE,
    question_id UUID NOT NULL,
    company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    grader_account_type TEXT NOT NULL CHECK (grader_account_type IN ('company', 'interviewer')),
    grader_account_id UUID NOT NULL,
    evidence JSONB NOT NULL CHECK (jsonb_typeof(evidence) = 'object'),
    graded_at TIMESTAMPTZ NOT NULL DEFAULT statement_timestamp(),
    PRIMARY KEY (attempt_id, question_id)
);

CREATE INDEX assessment_question_review_results_company_idx
    ON assessment_question_review_results (company_id, attempt_id);

ALTER TABLE assessment_stage_graders ENABLE ROW LEVEL SECURITY;
REVOKE ALL PRIVILEGES ON TABLE assessment_stage_graders FROM PUBLIC;
ALTER TABLE assessment_question_review_assignments ENABLE ROW LEVEL SECURITY;
ALTER TABLE assessment_question_review_results ENABLE ROW LEVEL SECURITY;
REVOKE ALL PRIVILEGES ON TABLE assessment_question_review_assignments, assessment_question_review_results FROM PUBLIC;

CREATE TABLE identity_access_audit (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    application_id UUID NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
    actor_company_id UUID NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    access_point TEXT NOT NULL CHECK (access_point IN ('finalist_list')),
    attempted_at TIMESTAMPTZ NOT NULL DEFAULT statement_timestamp(),
    identity_revealed BOOLEAN NOT NULL DEFAULT FALSE CHECK (identity_revealed = FALSE)
);

CREATE INDEX identity_access_audit_application_idx
    ON identity_access_audit (application_id, attempted_at DESC);

ALTER TABLE identity_access_audit ENABLE ROW LEVEL SECURITY;
REVOKE ALL PRIVILEGES ON TABLE identity_access_audit FROM PUBLIC;

-- +goose Down
-- Manual rollback reference only; Supabase executes the entire migration file.
/*
DROP TABLE assessment_stage_graders;
DROP TABLE assessment_question_review_assignments;
DROP TABLE assessment_question_review_results;
DROP TABLE identity_access_audit;
*/
