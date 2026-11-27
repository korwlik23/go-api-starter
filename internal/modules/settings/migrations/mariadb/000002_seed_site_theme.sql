-- +goose Up
INSERT IGNORE INTO system_settings (`key`, value, version)
VALUES ('site.theme', 'aurora', 1);

-- +goose Down
DELETE FROM system_settings
WHERE `key` = 'site.theme' AND value = 'aurora' AND version = 1;
