-- +goose Up

CREATE TABLE course_sources (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    course_id uuid REFERENCES courses(id) ON DELETE SET NULL,
    file_id uuid NOT NULL REFERENCES files(id) ON DELETE CASCADE,
    source_type text NOT NULL,
    status text NOT NULL,
    page_count integer NOT NULL DEFAULT 0,
    ocr_text text NOT NULL DEFAULT '',
    ocr_pages jsonb NOT NULL DEFAULT '[]'::jsonb,
    ocr_model text NOT NULL DEFAULT '',
    failure_code text NOT NULL DEFAULT '',
    validated_at timestamptz,
    sort_order integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT course_sources_type_check CHECK (source_type IN ('pdf', 'image')),
    CONSTRAINT course_sources_status_check CHECK (status IN ('processing', 'ready', 'failed')),
    CONSTRAINT course_sources_page_count_check CHECK (page_count >= 0),
    CONSTRAINT course_sources_order_check CHECK (sort_order >= 0),
    CONSTRAINT course_sources_file_unique UNIQUE (file_id)
);

CREATE INDEX course_sources_owner_idx
    ON course_sources (owner_user_id, created_at DESC);

CREATE INDEX course_sources_course_idx
    ON course_sources (course_id, sort_order)
    WHERE course_id IS NOT NULL;

-- +goose Down

DROP INDEX IF EXISTS course_sources_course_idx;
DROP INDEX IF EXISTS course_sources_owner_idx;
DROP TABLE IF EXISTS course_sources;
