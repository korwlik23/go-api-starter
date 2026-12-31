-- +goose Up
CREATE TABLE webhook_endpoints (
    id UUID NOT NULL,
    url VARCHAR(2048) NOT NULL,
    description VARCHAR(200) NOT NULL,
    event_types JSONB NOT NULL,
    enabled BOOLEAN NOT NULL,
    secret_key_version BIGINT NOT NULL,
    secret_nonce BYTEA NOT NULL,
    secret_ciphertext BYTEA NOT NULL,
    consecutive_failures INTEGER NOT NULL DEFAULT 0,
    auto_disabled_at TIMESTAMPTZ(6) NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ(6) NOT NULL,
    updated_at TIMESTAMPTZ(6) NOT NULL,
    CONSTRAINT webhook_endpoints_primary_key PRIMARY KEY (id),
    CONSTRAINT webhook_endpoints_failures_valid CHECK (consecutive_failures >= 0),
    CONSTRAINT webhook_endpoints_version_positive CHECK (version > 0)
);
CREATE TABLE webhook_deliveries (
    id UUID NOT NULL,
    endpoint_id UUID NOT NULL,
    event_id UUID NOT NULL,
    event_type VARCHAR(128) NOT NULL,
    payload TEXT NOT NULL,
    state VARCHAR(16) NOT NULL DEFAULT 'pending',
    attempts INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ(6) NOT NULL,
    last_status_code INTEGER NULL,
    last_latency_ms BIGINT NULL,
    last_failure VARCHAR(32) NULL,
    last_response VARCHAR(1024) NULL,
    last_attempt_at TIMESTAMPTZ(6) NULL,
    created_at TIMESTAMPTZ(6) NOT NULL,
    updated_at TIMESTAMPTZ(6) NOT NULL,
    CONSTRAINT webhook_deliveries_primary_key PRIMARY KEY (id),
    CONSTRAINT webhook_deliveries_event_unique UNIQUE (endpoint_id, event_id),
    CONSTRAINT webhook_deliveries_endpoint_fk FOREIGN KEY (endpoint_id) REFERENCES webhook_endpoints (id) ON DELETE CASCADE,
    CONSTRAINT webhook_deliveries_state_valid CHECK (state IN ('pending','succeeded','failed')),
    CONSTRAINT webhook_deliveries_attempts_valid CHECK (attempts >= 0)
);
CREATE INDEX webhook_deliveries_due_idx ON webhook_deliveries (state, next_attempt_at, id);
CREATE INDEX webhook_deliveries_log_idx ON webhook_deliveries (endpoint_id, created_at, id);
CREATE INDEX webhook_deliveries_retention_idx ON webhook_deliveries (created_at);

-- +goose Down
DROP TABLE webhook_deliveries;
DROP TABLE webhook_endpoints;
