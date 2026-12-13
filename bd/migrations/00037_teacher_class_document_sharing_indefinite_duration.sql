-- +goose Up

ALTER TABLE teacher_class_document_sharing_settings
    ALTER COLUMN duration_hours DROP NOT NULL;

ALTER TABLE teacher_class_document_sharing_settings
    DROP CONSTRAINT teacher_class_document_sharing_duration_check;

ALTER TABLE teacher_class_document_sharing_settings
    ADD CONSTRAINT teacher_class_document_sharing_duration_check
        CHECK (duration_hours IS NULL OR duration_hours IN (24, 48, 168, 336));

-- +goose Down

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM teacher_class_document_sharing_settings
        WHERE duration_hours IS NULL
    ) THEN
        RAISE EXCEPTION
            'Cannot revert indefinite document-sharing durations without changing saved preferences';
    END IF;
END
$$;

ALTER TABLE teacher_class_document_sharing_settings
    DROP CONSTRAINT teacher_class_document_sharing_duration_check;

ALTER TABLE teacher_class_document_sharing_settings
    ALTER COLUMN duration_hours SET NOT NULL;

ALTER TABLE teacher_class_document_sharing_settings
    ADD CONSTRAINT teacher_class_document_sharing_duration_check
        CHECK (duration_hours IN (24, 48, 168, 336));
