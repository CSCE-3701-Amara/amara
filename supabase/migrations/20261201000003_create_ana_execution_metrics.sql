CREATE TABLE ana_assessment_execution_metrics (
    attempt_id UUID PRIMARY KEY REFERENCES assessment_attempts(id) ON DELETE CASCADE,
    slowest_runtime_ms BIGINT CHECK (slowest_runtime_ms >= 0),
    peak_memory_bytes BIGINT CHECK (peak_memory_bytes >= 0),
    questions JSONB NOT NULL CHECK (jsonb_typeof(questions) = 'array')
);

ALTER TABLE ana_assessment_execution_metrics ENABLE ROW LEVEL SECURITY;
