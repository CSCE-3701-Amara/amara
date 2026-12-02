-- +goose Up
-- Repair databases where the original migration's rollback SQL also ran.
ALTER TABLE applications ADD COLUMN IF NOT EXISTS withdrawal_reason TEXT;

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid='applications'::regclass
          AND conname='applications_withdrawal_reason_check'
    ) THEN
        ALTER TABLE applications ADD CONSTRAINT applications_withdrawal_reason_check
            CHECK (withdrawal_reason IS NULL OR (length(btrim(withdrawal_reason)) BETWEEN 1 AND 2000));
    END IF;
END;
$$;
-- +goose StatementEnd
