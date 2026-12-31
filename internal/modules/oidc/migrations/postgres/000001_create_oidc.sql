-- +goose Up
CREATE TABLE oidc_login_attempts (
    state_hash BYTEA PRIMARY KEY,
    session_hash BYTEA NOT NULL,
    provider VARCHAR(32) COLLATE "C" NOT NULL,
    expires_at TIMESTAMPTZ(6) NOT NULL,
    CONSTRAINT oidc_login_attempts_hash_sizes CHECK (OCTET_LENGTH(state_hash) = 32 AND OCTET_LENGTH(session_hash) = 32)
);
CREATE INDEX oidc_login_attempts_expires_idx ON oidc_login_attempts (expires_at);
CREATE TABLE oidc_identities (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL,
    provider VARCHAR(32) COLLATE "C" NOT NULL,
    issuer VARCHAR(255) COLLATE "C" NOT NULL,
    subject VARCHAR(255) COLLATE "C" NOT NULL,
    created_at TIMESTAMPTZ(6) NOT NULL,
    last_login_at TIMESTAMPTZ(6) NULL,
    CONSTRAINT oidc_identities_user_fk FOREIGN KEY (user_id) REFERENCES users (id) ON UPDATE RESTRICT ON DELETE CASCADE,
    CONSTRAINT oidc_identities_subject_unique UNIQUE (issuer, subject),
    CONSTRAINT oidc_identities_user_provider_unique UNIQUE (user_id, provider),
    CONSTRAINT oidc_identities_subject_size CHECK (OCTET_LENGTH(subject) BETWEEN 1 AND 255)
);
-- +goose Down
DROP TABLE oidc_identities;
DROP TABLE oidc_login_attempts;
