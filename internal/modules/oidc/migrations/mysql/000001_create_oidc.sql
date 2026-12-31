-- +goose Up
CREATE TABLE oidc_login_attempts (
    state_hash BINARY(32) NOT NULL,
    session_hash BINARY(32) NOT NULL,
    provider VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    expires_at DATETIME(6) NOT NULL,
    CONSTRAINT oidc_login_attempts_primary_key PRIMARY KEY (state_hash)
) ENGINE=InnoDB DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE INDEX oidc_login_attempts_expires_idx ON oidc_login_attempts (expires_at);
CREATE TABLE oidc_identities (
    id BINARY(16) NOT NULL,
    user_id BINARY(16) NOT NULL,
    provider VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    issuer VARCHAR(255) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    subject VARCHAR(255) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    created_at DATETIME(6) NOT NULL,
    last_login_at DATETIME(6) NULL,
    CONSTRAINT oidc_identities_primary_key PRIMARY KEY (id),
    CONSTRAINT oidc_identities_user_fk FOREIGN KEY (user_id) REFERENCES users (id) ON UPDATE RESTRICT ON DELETE CASCADE,
    CONSTRAINT oidc_identities_subject_unique UNIQUE (issuer, subject),
    CONSTRAINT oidc_identities_user_provider_unique UNIQUE (user_id, provider),
    CONSTRAINT oidc_identities_subject_size CHECK (OCTET_LENGTH(subject) BETWEEN 1 AND 255)
) ENGINE=InnoDB DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
-- +goose Down
DROP TABLE oidc_identities;
DROP TABLE oidc_login_attempts;
