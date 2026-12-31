-- +goose Up
CREATE TABLE search_documents (
    translation_id UUID NOT NULL,
    account_id UUID NOT NULL,
    content_id UUID NOT NULL,
    locale_id UUID NOT NULL,
    translation_version BIGINT NOT NULL,
    index_format INTEGER NOT NULL,
    title_text VARCHAR(1024) COLLATE "C" NOT NULL,
    body_text TEXT COLLATE "C" NOT NULL,
    summary VARCHAR(200) NOT NULL,
    indexed_at TIMESTAMPTZ(6) NOT NULL,
    CONSTRAINT search_documents_primary_key PRIMARY KEY (translation_id),
    CONSTRAINT search_documents_translation_fk FOREIGN KEY (translation_id)
        REFERENCES content_translations (id) ON DELETE CASCADE,
    CONSTRAINT search_documents_version_valid CHECK (translation_version >= 0)
);
CREATE INDEX search_documents_content_idx ON search_documents (account_id, content_id);
CREATE TABLE search_grams (
    account_id UUID NOT NULL,
    locale_id UUID NOT NULL,
    gram VARCHAR(2) COLLATE "C" NOT NULL,
    translation_id UUID NOT NULL,
    CONSTRAINT search_grams_primary_key PRIMARY KEY (account_id, locale_id, gram, translation_id),
    CONSTRAINT search_grams_document_fk FOREIGN KEY (translation_id)
        REFERENCES search_documents (translation_id) ON DELETE CASCADE
);
CREATE INDEX search_grams_document_idx ON search_grams (translation_id);

-- +goose Down
DROP TABLE search_grams;
DROP TABLE search_documents;
