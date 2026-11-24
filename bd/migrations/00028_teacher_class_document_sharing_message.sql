-- +goose Up

ALTER TABLE teacher_class_document_sharing_settings
    ADD COLUMN message text NOT NULL DEFAULT '';

-- +goose Down

ALTER TABLE teacher_class_document_sharing_settings
    DROP COLUMN message;
