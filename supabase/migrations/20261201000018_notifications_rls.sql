-- Notification bodies and recipient addresses are private account data.
-- The application connects through the database owner/service credential;
-- client-facing Supabase API roles receive no row policies and therefore no rows.
ALTER TABLE notifications ENABLE ROW LEVEL SECURITY;

-- +goose Down
-- Manual rollback reference only; do not expose notification rows to clients.
/* ALTER TABLE notifications DISABLE ROW LEVEL SECURITY; */
