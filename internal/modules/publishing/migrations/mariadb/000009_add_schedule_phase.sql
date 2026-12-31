-- +goose Up
ALTER TABLE publication_schedules
    ADD COLUMN phase VARCHAR(16) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT 'publish',
    ADD CONSTRAINT publication_schedules_phase_valid
        CHECK (phase = 'publish' OR (phase = 'unpublish' AND unpublish_at IS NOT NULL));

-- +goose Down
ALTER TABLE publication_schedules
    DROP CONSTRAINT publication_schedules_phase_valid,
    DROP COLUMN phase;
