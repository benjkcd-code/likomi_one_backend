-- +goose Up

CREATE TABLE teacher_class_attendance_records (
    class_id uuid NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    attendance_date date NOT NULL,
    student_user_id uuid NOT NULL,
    status attendance_status NOT NULL CHECK (status IN ('present', 'absent')),
    marked_by uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (class_id, attendance_date, student_user_id),
    FOREIGN KEY (class_id, student_user_id)
        REFERENCES class_memberships(class_id, student_user_id)
        ON DELETE CASCADE
);

CREATE INDEX teacher_class_attendance_date_idx
    ON teacher_class_attendance_records (class_id, attendance_date);

-- +goose Down

DROP TABLE IF EXISTS teacher_class_attendance_records;
