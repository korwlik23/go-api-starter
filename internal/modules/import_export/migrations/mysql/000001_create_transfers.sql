-- +goose Up
CREATE TABLE import_export_transfers (
    id BINARY(16) PRIMARY KEY,
    account_id BINARY(16) NOT NULL,
    user_id BINARY(16) NOT NULL,
    request_id VARCHAR(128) NOT NULL,
    kind VARCHAR(16) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    status VARCHAR(16) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    overwrite BOOLEAN NOT NULL DEFAULT FALSE,
    bundle LONGTEXT NOT NULL,
    checksum VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    report LONGTEXT NOT NULL,
    failure VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    attempts INTEGER NOT NULL DEFAULT 0,
    lease_until DATETIME(6) NOT NULL,
    created_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL,
    expires_at DATETIME(6) NOT NULL,
    CONSTRAINT import_export_transfers_kind_valid CHECK (kind IN ('export', 'import')),
    CONSTRAINT import_export_transfers_status_valid CHECK (
        status IN ('reviewed', 'queued', 'running', 'done', 'failed')
    ),
    CONSTRAINT import_export_transfers_account_fk FOREIGN KEY (account_id)
        REFERENCES accounts (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE INDEX import_export_transfers_account_idx ON import_export_transfers (account_id, kind, created_at);
CREATE INDEX import_export_transfers_work_idx ON import_export_transfers (status, lease_until);
CREATE INDEX import_export_transfers_expiry_idx ON import_export_transfers (expires_at);

-- +goose Down
DROP TABLE import_export_transfers;
