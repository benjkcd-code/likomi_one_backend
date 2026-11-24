-- +goose Up

ALTER TABLE syllabus_chapters
    ADD COLUMN IF NOT EXISTS weekday smallint;

ALTER TABLE syllabus_chapters
    DROP CONSTRAINT IF EXISTS syllabus_chapters_weekday_check;

ALTER TABLE syllabus_chapters
    ADD CONSTRAINT syllabus_chapters_weekday_check
    CHECK (weekday IS NULL OR weekday BETWEEN 1 AND 7);

-- +goose Down

ALTER TABLE syllabus_chapters
    DROP CONSTRAINT IF EXISTS syllabus_chapters_weekday_check;

ALTER TABLE syllabus_chapters
    DROP COLUMN IF EXISTS weekday;
