-- +goose Up
CREATE TABLE analytics_page_views (
    account_id BINARY(16) NOT NULL,
    day DATE NOT NULL,
    locale VARCHAR(35) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    path VARCHAR(512) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
    views BIGINT NOT NULL,
    CONSTRAINT analytics_page_views_primary_key PRIMARY KEY (account_id, day, locale, path),
    CONSTRAINT analytics_page_views_account_fk FOREIGN KEY (account_id) REFERENCES accounts (id) ON DELETE CASCADE,
    CONSTRAINT analytics_page_views_views_valid CHECK (views > 0)
) ENGINE=InnoDB DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE INDEX analytics_page_views_day_idx ON analytics_page_views (day);

-- +goose Down
DROP TABLE analytics_page_views;
