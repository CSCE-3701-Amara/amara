-- +goose Up
ALTER TABLE auth_managed_credential_challenges
    DROP CONSTRAINT auth_managed_credential_challenges_account_type_check,
    ADD CONSTRAINT auth_managed_credential_challenges_account_type_check
        CHECK (account_type IN ('candidate', 'interviewer', 'company', 'system_admin'));

CREATE TABLE auth_password_reset_requests (
    account_type TEXT NOT NULL CHECK (account_type IN ('candidate', 'interviewer', 'company', 'system_admin')),
    account_id UUID NOT NULL,
    requested_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (account_type, account_id)
);

-- +goose Down
/*
DROP TABLE auth_password_reset_requests;
DELETE FROM auth_managed_credential_challenges WHERE account_type = 'system_admin';
ALTER TABLE auth_managed_credential_challenges
    DROP CONSTRAINT auth_managed_credential_challenges_account_type_check,
    ADD CONSTRAINT auth_managed_credential_challenges_account_type_check
        CHECK (account_type IN ('candidate', 'interviewer', 'company'));
*/
