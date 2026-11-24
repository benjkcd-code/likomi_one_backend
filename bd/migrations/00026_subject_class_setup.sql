-- +goose Up

ALTER TABLE class_subjects
    ADD COLUMN annual_hours integer
        CHECK (annual_hours IS NULL OR annual_hours BETWEEN 1 AND 2000);

ALTER TABLE class_sac_documents
    ADD COLUMN class_subject_id uuid REFERENCES class_subjects(id) ON DELETE CASCADE;

CREATE INDEX class_sac_documents_subject_idx
    ON class_sac_documents (class_subject_id)
    WHERE class_subject_id IS NOT NULL;

-- +goose Down

DROP INDEX IF EXISTS class_sac_documents_subject_idx;

ALTER TABLE class_sac_documents
    DROP COLUMN IF EXISTS class_subject_id;

ALTER TABLE class_subjects
    DROP COLUMN IF EXISTS annual_hours;
