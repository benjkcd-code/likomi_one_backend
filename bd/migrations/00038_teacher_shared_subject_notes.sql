-- +goose Up

CREATE TABLE class_subject_notes (
    class_subject_id uuid PRIMARY KEY
        REFERENCES class_subjects(id) ON DELETE CASCADE,
    updated_by uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    content text NOT NULL
        CHECK (char_length(content) <= 4000),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down

DROP TABLE IF EXISTS class_subject_notes;
