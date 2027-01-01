-- +goose Up

ALTER TABLE news
    ADD COLUMN class_subject_id uuid REFERENCES class_subjects(id) ON DELETE SET NULL;

-- +goose Down

ALTER TABLE news DROP COLUMN class_subject_id;
