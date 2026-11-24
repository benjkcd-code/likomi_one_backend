-- +goose Up

ALTER TABLE syllabus_chapters
    ADD COLUMN IF NOT EXISTS scheduled_on date;

UPDATE syllabus_chapters
SET scheduled_on =
    (created_at AT TIME ZONE 'Africa/Brazzaville')::date
    + (
        weekday::integer
        - EXTRACT(
            ISODOW FROM created_at AT TIME ZONE 'Africa/Brazzaville'
        )::integer
        + 7
    ) % 7
WHERE weekday IS NOT NULL
  AND scheduled_on IS NULL;

ALTER TABLE syllabus_chapters
    ADD CONSTRAINT syllabus_chapters_scheduled_on_weekday_check
    CHECK (
        scheduled_on IS NULL
        OR (
            weekday IS NOT NULL
            AND EXTRACT(ISODOW FROM scheduled_on)::integer = weekday
        )
    );

ALTER TABLE syllabus_parts
    ADD COLUMN IF NOT EXISTS is_completed boolean NOT NULL DEFAULT false;

-- +goose Down

ALTER TABLE syllabus_parts
    DROP COLUMN IF EXISTS is_completed;

ALTER TABLE syllabus_chapters
    DROP CONSTRAINT IF EXISTS syllabus_chapters_scheduled_on_weekday_check;

ALTER TABLE syllabus_chapters
    DROP COLUMN IF EXISTS scheduled_on;
