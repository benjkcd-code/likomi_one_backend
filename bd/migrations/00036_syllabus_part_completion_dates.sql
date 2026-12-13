-- +goose Up

ALTER TABLE syllabus_parts
    ADD COLUMN completed_on date,
    ADD CONSTRAINT syllabus_parts_completed_on_requires_completed
        CHECK (completed_on IS NULL OR is_completed);

-- +goose Down

ALTER TABLE syllabus_parts
    DROP CONSTRAINT syllabus_parts_completed_on_requires_completed,
    DROP COLUMN completed_on;
