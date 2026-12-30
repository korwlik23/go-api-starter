-- +goose Up
CREATE TABLE outbox_events (
    id BINARY(16) NOT NULL,
    name VARCHAR(128) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    account_id BINARY(16) NOT NULL,
    subject_id BINARY(16) NOT NULL,
    data JSON NOT NULL,
    state VARCHAR(16) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT 'pending',
    attempts INTEGER NOT NULL DEFAULT 0,
    available_at DATETIME(6) NOT NULL,
    last_error VARCHAR(2048) NULL,
    occurred_at DATETIME(6) NOT NULL,
    updated_at DATETIME(6) NOT NULL,
    CONSTRAINT outbox_events_primary_key PRIMARY KEY (id),
    CONSTRAINT outbox_events_name_valid CHECK (name REGEXP '^[a-z][a-z0-9_.]{0,127}$'),
    CONSTRAINT outbox_events_state_valid CHECK (state IN ('pending','done','failed')),
    CONSTRAINT outbox_events_attempts_valid CHECK (attempts >= 0)
) ENGINE=InnoDB DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE INDEX outbox_events_due_idx ON outbox_events (state, available_at, id);
CREATE INDEX outbox_events_retention_idx ON outbox_events (state, updated_at);

-- +goose Down
DROP TABLE outbox_events;
