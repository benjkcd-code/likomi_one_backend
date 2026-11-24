-- +goose Up

CREATE TABLE exercises (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    lesson_id uuid NOT NULL REFERENCES lessons(id) ON DELETE CASCADE,
    title text NOT NULL,
    question text NOT NULL,
    choices jsonb NOT NULL DEFAULT '[]'::jsonb,
    answer text NOT NULL,
    hint text,
    correction jsonb NOT NULL DEFAULT '[]'::jsonb,
    full_correction text,
    sort_order integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (lesson_id, sort_order)
);

CREATE TABLE exercise_drafts (
    exercise_id uuid NOT NULL REFERENCES exercises(id) ON DELETE CASCADE,
    student_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    choice text NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (exercise_id, student_user_id)
);

CREATE TABLE exercise_answers (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    exercise_id uuid NOT NULL REFERENCES exercises(id) ON DELETE CASCADE,
    student_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    client_id text,
    choice text NOT NULL,
    used_hint boolean NOT NULL DEFAULT false,
    is_correct boolean NOT NULL,
    submitted_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX exercise_answers_idempotency_idx
    ON exercise_answers (student_user_id, client_id)
    WHERE client_id IS NOT NULL;
CREATE INDEX exercise_answers_student_idx
    ON exercise_answers (student_user_id, exercise_id, submitted_at DESC);

CREATE TABLE homework (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    class_subject_id uuid NOT NULL REFERENCES class_subjects(id) ON DELETE CASCADE,
    lesson_id uuid REFERENCES lessons(id) ON DELETE SET NULL,
    exercise_id uuid REFERENCES exercises(id) ON DELETE SET NULL,
    created_by uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    title text NOT NULL,
    instructions text,
    assigned_at timestamptz NOT NULL DEFAULT now(),
    due_at timestamptz,
    platform text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE homework_status (
    homework_id uuid NOT NULL REFERENCES homework(id) ON DELETE CASCADE,
    student_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    is_done boolean NOT NULL DEFAULT false,
    done_at timestamptz,
    submission_file_id uuid,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (homework_id, student_user_id)
);

CREATE TABLE assessments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    class_subject_id uuid NOT NULL REFERENCES class_subjects(id) ON DELETE CASCADE,
    created_by uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    title text NOT NULL,
    summary text,
    scheduled_at timestamptz,
    material text,
    announced boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE assessment_topics (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    assessment_id uuid NOT NULL REFERENCES assessments(id) ON DELETE CASCADE,
    title text NOT NULL,
    detail text,
    chapter_id uuid REFERENCES syllabus_chapters(id) ON DELETE SET NULL,
    sort_order integer NOT NULL DEFAULT 0,
    UNIQUE (assessment_id, sort_order)
);

CREATE TABLE evaluations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    class_id uuid NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    class_subject_id uuid REFERENCES class_subjects(id) ON DELETE SET NULL,
    created_by uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    title text NOT NULL,
    max_score numeric(7, 2) NOT NULL CHECK (max_score > 0),
    evaluated_at date,
    published_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE grades (
    evaluation_id uuid NOT NULL REFERENCES evaluations(id) ON DELETE CASCADE,
    student_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    score numeric(7, 2) CHECK (score IS NULL OR score >= 0),
    comment text,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (evaluation_id, student_user_id)
);

ALTER TABLE homework_status
    ADD CONSTRAINT homework_status_submission_file_fk
    FOREIGN KEY (submission_file_id) REFERENCES files(id) ON DELETE SET NULL;

-- +goose Down

ALTER TABLE homework_status DROP CONSTRAINT IF EXISTS homework_status_submission_file_fk;
DROP INDEX IF EXISTS exercise_answers_student_idx;
DROP INDEX IF EXISTS exercise_answers_idempotency_idx;
DROP TABLE IF EXISTS grades;
DROP TABLE IF EXISTS evaluations;
DROP TABLE IF EXISTS assessment_topics;
DROP TABLE IF EXISTS assessments;
DROP TABLE IF EXISTS homework_status;
DROP TABLE IF EXISTS homework;
DROP TABLE IF EXISTS exercise_answers;
DROP TABLE IF EXISTS exercise_drafts;
DROP TABLE IF EXISTS exercises;
