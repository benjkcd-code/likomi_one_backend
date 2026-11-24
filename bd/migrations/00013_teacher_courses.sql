-- +goose Up

CREATE TABLE courses (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    class_id uuid NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    created_by uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    title text NOT NULL,
    status text NOT NULL DEFAULT 'draft',
    validated_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT courses_title_check CHECK (char_length(title) BETWEEN 1 AND 200),
    CONSTRAINT courses_status_check CHECK (status IN ('draft', 'published'))
);

CREATE INDEX courses_teacher_idx ON courses (created_by, updated_at DESC);
CREATE INDEX courses_class_idx ON courses (class_id, updated_at DESC);

CREATE TABLE course_sections (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    course_id uuid NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    title text NOT NULL,
    sort_order integer NOT NULL DEFAULT 0,
    CONSTRAINT course_sections_title_check
        CHECK (char_length(title) BETWEEN 1 AND 200),
    CONSTRAINT course_sections_order_check CHECK (sort_order >= 0),
    UNIQUE (course_id, sort_order)
);

CREATE TABLE course_blocks (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    section_id uuid NOT NULL REFERENCES course_sections(id) ON DELETE CASCADE,
    kind text NOT NULL,
    body text NOT NULL DEFAULT '',
    attachment text NOT NULL DEFAULT '',
    answer text NOT NULL DEFAULT '',
    sort_order integer NOT NULL DEFAULT 0,
    CONSTRAINT course_blocks_kind_check CHECK (kind IN (
        'heading', 'paragraph', 'image', 'pdf', 'link', 'exercise'
    )),
    CONSTRAINT course_blocks_order_check CHECK (sort_order >= 0),
    UNIQUE (section_id, sort_order)
);

-- +goose Down

DROP TABLE IF EXISTS course_blocks;
DROP TABLE IF EXISTS course_sections;
DROP INDEX IF EXISTS courses_class_idx;
DROP INDEX IF EXISTS courses_teacher_idx;
DROP TABLE IF EXISTS courses;
