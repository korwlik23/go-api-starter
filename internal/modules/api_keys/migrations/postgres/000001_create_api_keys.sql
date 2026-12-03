-- +goose Up
CREATE TABLE api_keys (
    id UUID PRIMARY KEY,
    account_id UUID NOT NULL,
    owner_user_id UUID NOT NULL,
    name VARCHAR(100) NOT NULL,
    prefix CHAR(8) COLLATE "C" NOT NULL,
    secret_hash BYTEA NOT NULL,
    scopes TEXT COLLATE "C" NOT NULL,
    expires_at TIMESTAMPTZ(6) NULL,
    revoked_at TIMESTAMPTZ(6) NULL,
    last_used_at TIMESTAMPTZ(6) NULL,
    created_at TIMESTAMPTZ(6) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT api_keys_account_fk FOREIGN KEY (account_id) REFERENCES accounts (id) ON UPDATE RESTRICT ON DELETE CASCADE,
    CONSTRAINT api_keys_owner_fk FOREIGN KEY (owner_user_id) REFERENCES users (id) ON UPDATE RESTRICT ON DELETE CASCADE,
    CONSTRAINT api_keys_prefix_unique UNIQUE (prefix),
    CONSTRAINT api_keys_prefix_valid CHECK (prefix ~ '^[a-z0-9]{8}$'),
    CONSTRAINT api_keys_secret_hash_size CHECK (OCTET_LENGTH(secret_hash) = 32),
    CONSTRAINT api_keys_name_valid CHECK (CHAR_LENGTH(name) BETWEEN 1 AND 100),
    CONSTRAINT api_keys_scopes_valid CHECK (OCTET_LENGTH(scopes) BETWEEN 1 AND 8192)
);
CREATE INDEX api_keys_account_created_idx ON api_keys (account_id, created_at DESC, id DESC);
-- +goose Down
DROP TABLE api_keys;
