-- +goose Up
ALTER TABLE users
    ADD COLUMN email_verified_at TIMESTAMPTZ(6) NULL;

UPDATE users
SET email_verified_at = created_at
WHERE email_verified_at IS NULL;

-- +goose Down
ALTER TABLE users DROP COLUMN email_verified_at;
