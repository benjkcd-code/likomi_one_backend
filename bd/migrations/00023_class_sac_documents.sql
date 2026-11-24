-- +goose Up

CREATE TABLE class_sac_documents (
    class_id uuid NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    teacher_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    document_id uuid NOT NULL REFERENCES sac_documents(id) ON DELETE CASCADE,
    sort_order integer NOT NULL CHECK (sort_order >= 0),
    attached_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (class_id, teacher_user_id, document_id),
    UNIQUE (class_id, teacher_user_id, sort_order)
);

CREATE INDEX class_sac_documents_document_idx
    ON class_sac_documents (document_id);

-- +goose Down

DROP INDEX IF EXISTS class_sac_documents_document_idx;
DROP TABLE IF EXISTS class_sac_documents;
