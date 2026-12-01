-- +goose Up
ALTER TABLE pipeline_versions
    ADD COLUMN graph_draft JSONB,
    ADD COLUMN graph_revision BIGINT NOT NULL DEFAULT 0;

-- +goose Down
-- Manual rollback reference only. Supabase executes the full file.
/* ALTER TABLE pipeline_versions DROP COLUMN graph_draft, DROP COLUMN graph_revision; */
