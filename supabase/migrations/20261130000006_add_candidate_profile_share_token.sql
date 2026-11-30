-- +goose Up
ALTER TABLE candidates ADD COLUMN profile_share_token UUID UNIQUE;

-- +goose Down
/*
ALTER TABLE candidates DROP COLUMN profile_share_token;
*/
