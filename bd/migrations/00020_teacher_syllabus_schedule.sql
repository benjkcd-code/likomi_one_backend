-- +goose Up

ALTER TABLE syllabus_chapters
    ADD COLUMN IF NOT EXISTS page_label text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS note text NOT NULL DEFAULT '';

ALTER TABLE class_subjects
    ADD COLUMN IF NOT EXISTS schedule_configured boolean NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS class_subject_schedule_slots (
    class_subject_id uuid NOT NULL REFERENCES class_subjects(id) ON DELETE CASCADE,
    weekday smallint NOT NULL CHECK (weekday BETWEEN 1 AND 5),
    time_label text NOT NULL DEFAULT '',
    room text NOT NULL DEFAULT '',
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (class_subject_id, weekday),
    CHECK (char_length(time_label) <= 80),
    CHECK (char_length(room) <= 100)
);

CREATE TABLE IF NOT EXISTS syllabus_chapter_documents (
    chapter_id uuid NOT NULL REFERENCES syllabus_chapters(id) ON DELETE CASCADE,
    document_id uuid NOT NULL REFERENCES sac_documents(id) ON DELETE CASCADE,
    sort_order integer NOT NULL CHECK (sort_order >= 0),
    PRIMARY KEY (chapter_id, document_id),
    UNIQUE (chapter_id, sort_order)
);

-- +goose Down

DROP TABLE IF EXISTS syllabus_chapter_documents;
DROP TABLE IF EXISTS class_subject_schedule_slots;
ALTER TABLE class_subjects
    DROP COLUMN IF EXISTS schedule_configured;
ALTER TABLE syllabus_chapters
    DROP COLUMN IF EXISTS note,
    DROP COLUMN IF EXISTS page_label;
