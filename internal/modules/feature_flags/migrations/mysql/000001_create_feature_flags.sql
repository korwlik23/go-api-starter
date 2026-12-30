-- +goose Up
CREATE TABLE feature_flags (
    flag_key VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    description VARCHAR(200) NOT NULL,
    enabled BOOLEAN NOT NULL,
    rollout_percentage SMALLINT NOT NULL,
    is_public BOOLEAN NOT NULL,
    version BIGINT NOT NULL DEFAULT 1,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    CONSTRAINT feature_flags_primary_key PRIMARY KEY (flag_key),
    CONSTRAINT feature_flags_key_valid CHECK (flag_key REGEXP '^[a-z][a-z0-9]*([._-][a-z0-9]+)*$'),
    CONSTRAINT feature_flags_rollout_valid CHECK (rollout_percentage BETWEEN 0 AND 100),
    CONSTRAINT feature_flags_version_positive CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
-- +goose Down
DROP TABLE feature_flags;
