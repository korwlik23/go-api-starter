-- +goose Up
CREATE TABLE outbox_events (
    id UUID NOT NULL,
    name VARCHAR(128) NOT NULL,
    account_id UUID NOT NULL,
    subject_id UUID NOT NULL,
    data JSONB NOT NULL,
    state VARCHAR(16) NOT NULL DEFAULT 'pending',
    attempts INTEGER NOT NULL DEFAULT 0,
    available_at TIMESTAMPTZ(6) NOT NULL,
    last_error VARCHAR(2048) NULL,
    occurred_at TIMESTAMPTZ(6) NOT NULL,
    updated_at TIMESTAMPTZ(6) NOT NULL,
    CONSTRAINT outbox_events_primary_key PRIMARY KEY (id),
    CONSTRAINT outbox_events_name_valid CHECK (name ~ '^[a-z][a-z0-9_.]{0,127}$'),
    CONSTRAINT outbox_events_state_valid CHECK (state IN ('pending','done','failed')),
    CONSTRAINT outbox_events_attempts_valid CHECK (attempts >= 0)
);
CREATE INDEX outbox_events_due_idx ON outbox_events (state, available_at, id);
CREATE INDEX outbox_events_retention_idx ON outbox_events (state, updated_at);

-- +goose Down
DROP TABLE outbox_events;
