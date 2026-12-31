-- +goose Up
CREATE TABLE search_documents (
    translation_id BINARY(16) NOT NULL,
    account_id BINARY(16) NOT NULL,
    content_id BINARY(16) NOT NULL,
    locale_id BINARY(16) NOT NULL,
    translation_version BIGINT NOT NULL,
    index_format INTEGER NOT NULL,
    title_text VARCHAR(1024) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    body_text MEDIUMTEXT CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    summary VARCHAR(200) NOT NULL,
    indexed_at DATETIME(6) NOT NULL,
    CONSTRAINT search_documents_primary_key PRIMARY KEY (translation_id),
    CONSTRAINT search_documents_translation_fk FOREIGN KEY (translation_id)
        REFERENCES content_translations (id) ON DELETE CASCADE,
    CONSTRAINT search_documents_version_valid CHECK (translation_version >= 0)
) ENGINE=InnoDB DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE INDEX search_documents_content_idx ON search_documents (account_id, content_id);
CREATE TABLE search_grams (
    account_id BINARY(16) NOT NULL,
    locale_id BINARY(16) NOT NULL,
    gram VARCHAR(2) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    translation_id BINARY(16) NOT NULL,
    CONSTRAINT search_grams_primary_key PRIMARY KEY (account_id, locale_id, gram, translation_id),
    INDEX search_grams_document_idx (translation_id),
    CONSTRAINT search_grams_document_fk FOREIGN KEY (translation_id)
        REFERENCES search_documents (translation_id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;

-- +goose Down
DROP TABLE search_grams;
DROP TABLE search_documents;
