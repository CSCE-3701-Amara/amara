-- +goose Up
ALTER TABLE auth_company_registration_requests ADD COLUMN requester_name TEXT;

-- +goose Down
-- Manual rollback reference only; Supabase executes the entire migration file.
/*
ALTER TABLE auth_company_registration_requests DROP COLUMN requester_name;
*/
