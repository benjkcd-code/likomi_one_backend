-- +goose Up

CREATE TABLE student_free_notes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    student_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    content text NOT NULL,
    class_subject_id uuid REFERENCES class_subjects(id) ON DELETE SET NULL,
    chapter_id uuid REFERENCES syllabus_chapters(id) ON DELETE SET NULL,
    lesson_id uuid REFERENCES lessons(id) ON DELETE SET NULL,
    bold_ranges jsonb NOT NULL DEFAULT '[]'::jsonb,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (char_length(content) BETWEEN 1 AND 4000),
    CHECK (jsonb_typeof(bold_ranges) = 'array')
);

CREATE INDEX student_free_notes_owner_idx
    ON student_free_notes (student_user_id, created_at DESC, id);

-- +goose Down

DROP INDEX IF EXISTS student_free_notes_owner_idx;
DROP TABLE IF EXISTS student_free_notes;
