-- +goose Up
CREATE TABLE api_keys (
    id BINARY(16) NOT NULL,
    account_id BINARY(16) NOT NULL,
    owner_user_id BINARY(16) NOT NULL,
    name VARCHAR(100) NOT NULL,
    prefix CHAR(8) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    secret_hash VARBINARY(64) NOT NULL,
    scopes TEXT CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    expires_at DATETIME(6) NULL,
    revoked_at DATETIME(6) NULL,
    last_used_at DATETIME(6) NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    CONSTRAINT api_keys_primary_key PRIMARY KEY (id),
    CONSTRAINT api_keys_account_fk FOREIGN KEY (account_id) REFERENCES accounts (id) ON UPDATE RESTRICT ON DELETE CASCADE,
    CONSTRAINT api_keys_owner_fk FOREIGN KEY (owner_user_id) REFERENCES users (id) ON UPDATE RESTRICT ON DELETE CASCADE,
    CONSTRAINT api_keys_prefix_unique UNIQUE (prefix),
    CONSTRAINT api_keys_prefix_valid CHECK (prefix REGEXP '^[a-z0-9]{8}$'),
    CONSTRAINT api_keys_secret_hash_size CHECK (OCTET_LENGTH(secret_hash) = 32),
    CONSTRAINT api_keys_name_valid CHECK (CHAR_LENGTH(name) BETWEEN 1 AND 100),
    CONSTRAINT api_keys_scopes_valid CHECK (OCTET_LENGTH(scopes) BETWEEN 1 AND 8192)
) ENGINE=InnoDB DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE INDEX api_keys_account_created_idx ON api_keys (account_id, created_at, id);
-- +goose Down
DROP TABLE api_keys;
