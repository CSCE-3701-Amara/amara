-- +goose Up
ALTER TABLE interviewers
    ADD COLUMN banned BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN ban_reason TEXT;

CREATE TABLE auth_account_administration_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    administrator_id UUID NOT NULL REFERENCES auth_system_administrators(id),
    account_id UUID NOT NULL,
    account_type TEXT NOT NULL CHECK (account_type IN ('candidate', 'interviewer', 'company')),
    action TEXT NOT NULL,
    reason TEXT NOT NULL CHECK (btrim(reason) <> ''),
    created_at TIMESTAMP NOT NULL DEFAULT now()
);
