-- +goose Up

CREATE TABLE teacher_class_document_sharing_settings (
    class_id uuid NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    teacher_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    subject_id uuid REFERENCES class_subjects(id) ON DELETE SET NULL,
    target_students boolean NOT NULL,
    target_parents boolean NOT NULL,
    duration_hours integer NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (class_id, teacher_user_id),
    CONSTRAINT teacher_class_document_sharing_recipient_check
        CHECK (target_students OR target_parents),
    CONSTRAINT teacher_class_document_sharing_duration_check
        CHECK (duration_hours IN (24, 48, 168, 336))
);

-- +goose Down

DROP TABLE IF EXISTS teacher_class_document_sharing_settings;
