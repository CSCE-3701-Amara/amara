CREATE TABLE ana_technical_scorecards (
    attempt_id UUID PRIMARY KEY REFERENCES assessment_attempts(id) ON DELETE CASCADE,
    passed_cases INTEGER NOT NULL,
    total_cases INTEGER NOT NULL CHECK (total_cases > 0),
    pass_rate_score INTEGER NOT NULL CHECK (pass_rate_score BETWEEN 0 AND 100),
    runtime_failures JSONB NOT NULL CHECK (jsonb_typeof(runtime_failures) = 'array'),
    CHECK (passed_cases BETWEEN 0 AND total_cases),
    CHECK (runtime_failures = '[]'::jsonb OR pass_rate_score = 0)
);

ALTER TABLE ana_technical_scorecards ENABLE ROW LEVEL SECURITY;
