-- +goose Up

CREATE TABLE class_subjects (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    class_id uuid NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    teacher_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
    name text NOT NULL,
    sort_order integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (class_id, name)
);

CREATE TABLE syllabus_chapters (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    class_subject_id uuid NOT NULL REFERENCES class_subjects(id) ON DELETE CASCADE,
    title text NOT NULL,
    first_page integer CHECK (first_page IS NULL OR first_page > 0),
    last_page integer CHECK (last_page IS NULL OR last_page >= first_page),
    sort_order integer NOT NULL DEFAULT 0,
    to_check boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (class_subject_id, sort_order)
);

CREATE TABLE syllabus_parts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    chapter_id uuid NOT NULL REFERENCES syllabus_chapters(id) ON DELETE CASCADE,
    title text NOT NULL,
    sort_order integer NOT NULL DEFAULT 0,
    UNIQUE (chapter_id, sort_order)
);

CREATE TYPE lesson_status AS ENUM ('planned', 'prepared', 'published', 'cancelled');

CREATE TABLE lessons (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    class_subject_id uuid NOT NULL REFERENCES class_subjects(id) ON DELETE CASCADE,
    chapter_id uuid REFERENCES syllabus_chapters(id) ON DELETE SET NULL,
    created_by uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    title text NOT NULL,
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL,
    room text,
    previous_room text,
    status lesson_status NOT NULL DEFAULT 'planned',
    summary text,
    essentials text,
    teacher_note text,
    validated_at timestamptz,
    published_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (ends_at > starts_at)
);

CREATE INDEX lessons_subject_schedule_idx ON lessons (class_subject_id, starts_at);

CREATE TABLE lesson_content_items (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    lesson_id uuid NOT NULL REFERENCES lessons(id) ON DELETE CASCADE,
    label text NOT NULL,
    detail text,
    is_done boolean NOT NULL DEFAULT false,
    sort_order integer NOT NULL DEFAULT 0,
    UNIQUE (lesson_id, sort_order)
);

ALTER TABLE student_preferences
    ADD CONSTRAINT student_preferences_last_subject_fk
    FOREIGN KEY (last_subject_id) REFERENCES class_subjects(id) ON DELETE SET NULL;

-- +goose Down

ALTER TABLE student_preferences DROP CONSTRAINT IF EXISTS student_preferences_last_subject_fk;
DROP TABLE IF EXISTS lesson_content_items;
DROP INDEX IF EXISTS lessons_subject_schedule_idx;
DROP TABLE IF EXISTS lessons;
DROP TYPE IF EXISTS lesson_status;
DROP TABLE IF EXISTS syllabus_parts;
DROP TABLE IF EXISTS syllabus_chapters;
DROP TABLE IF EXISTS class_subjects;
