-- +goose Up

ALTER TABLE teacher_class_document_sharing_settings
    ADD COLUMN target_student_ids uuid[] NOT NULL DEFAULT '{}';

-- +goose Down

ALTER TABLE teacher_class_document_sharing_settings
    DROP COLUMN target_student_ids;
