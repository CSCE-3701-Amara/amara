-- +goose Up
ALTER TABLE pipeline_executions
    ADD COLUMN finalist_rejection_reason TEXT;
ALTER TABLE pipeline_executions ENABLE ROW LEVEL SECURITY;

-- +goose Down
/*
ALTER TABLE pipeline_executions DROP COLUMN finalist_rejection_reason;
ALTER TABLE pipeline_executions DISABLE ROW LEVEL SECURITY;
*/
