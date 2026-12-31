-- +goose Up
CREATE TABLE import_export_transfers (
    id UUID PRIMARY KEY,
    account_id UUID NOT NULL,
    user_id UUID NOT NULL,
    request_id VARCHAR(128) NOT NULL,
    kind VARCHAR(16) COLLATE "C" NOT NULL,
    status VARCHAR(16) COLLATE "C" NOT NULL,
    overwrite BOOLEAN NOT NULL DEFAULT FALSE,
    bundle TEXT NOT NULL,
    checksum VARCHAR(64) COLLATE "C" NOT NULL,
    report TEXT NOT NULL,
    failure VARCHAR(64) COLLATE "C" NOT NULL,
    attempts INTEGER NOT NULL DEFAULT 0,
    lease_until TIMESTAMPTZ(6) NOT NULL,
    created_at TIMESTAMPTZ(6) NOT NULL,
    updated_at TIMESTAMPTZ(6) NOT NULL,
    expires_at TIMESTAMPTZ(6) NOT NULL,
    CONSTRAINT import_export_transfers_kind_valid CHECK (kind IN ('export', 'import')),
    CONSTRAINT import_export_transfers_status_valid CHECK (
        status IN ('reviewed', 'queued', 'running', 'done', 'failed')
    ),
    CONSTRAINT import_export_transfers_account_fk FOREIGN KEY (account_id)
        REFERENCES accounts (id) ON DELETE CASCADE
);
CREATE INDEX import_export_transfers_account_idx ON import_export_transfers (account_id, kind, created_at);
CREATE INDEX import_export_transfers_work_idx ON import_export_transfers (status, lease_until);
CREATE INDEX import_export_transfers_expiry_idx ON import_export_transfers (expires_at);

-- +goose Down
DROP TABLE import_export_transfers;
