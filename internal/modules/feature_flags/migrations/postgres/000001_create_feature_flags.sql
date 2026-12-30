-- +goose Up
CREATE TABLE feature_flags (
    flag_key VARCHAR(64) COLLATE "C" PRIMARY KEY,
    description VARCHAR(200) NOT NULL,
    enabled BOOLEAN NOT NULL,
    rollout_percentage SMALLINT NOT NULL,
    is_public BOOLEAN NOT NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ(6) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ(6) NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT feature_flags_key_valid CHECK (flag_key ~ '^[a-z][a-z0-9]*([._-][a-z0-9]+)*$'),
    CONSTRAINT feature_flags_rollout_valid CHECK (rollout_percentage BETWEEN 0 AND 100),
    CONSTRAINT feature_flags_version_positive CHECK (version > 0)
);
-- +goose Down
DROP TABLE feature_flags;
