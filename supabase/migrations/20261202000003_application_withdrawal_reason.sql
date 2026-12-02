-- +goose Up
ALTER TABLE applications
    ADD COLUMN withdrawal_reason TEXT;

ALTER TABLE applications
    ADD CONSTRAINT applications_withdrawal_reason_check
        CHECK (withdrawal_reason IS NULL OR (length(btrim(withdrawal_reason)) BETWEEN 1 AND 2000));

-- +goose Down
-- Manual rollback reference only; Supabase executes the entire migration file.
/*
ALTER TABLE applications
    DROP CONSTRAINT applications_withdrawal_reason_check,
    DROP COLUMN withdrawal_reason;
*/
