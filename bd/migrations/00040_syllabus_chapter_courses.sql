-- +goose Up

CREATE TABLE syllabus_chapter_courses (
    chapter_id uuid NOT NULL REFERENCES syllabus_chapters(id) ON DELETE CASCADE,
    course_id uuid NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    sort_order integer NOT NULL DEFAULT 0,
    CONSTRAINT syllabus_chapter_courses_order_check CHECK (sort_order >= 0),
    PRIMARY KEY (chapter_id, course_id),
    UNIQUE (chapter_id, sort_order)
);

CREATE INDEX syllabus_chapter_courses_course_idx
    ON syllabus_chapter_courses (course_id);

-- +goose Down

DROP TABLE IF EXISTS syllabus_chapter_courses;
