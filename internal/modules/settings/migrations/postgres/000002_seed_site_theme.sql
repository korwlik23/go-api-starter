-- +goose Up
INSERT INTO system_settings (key, value, version)
VALUES ('site.theme', 'aurora', 1)
ON CONFLICT (key) DO NOTHING;

-- +goose Down
DELETE FROM system_settings
WHERE key = 'site.theme' AND value = 'aurora' AND version = 1;
