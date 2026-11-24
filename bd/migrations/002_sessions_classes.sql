-- +goose Up

CREATE TYPE class_membership_status AS ENUM ('pending', 'active', 'refused');

CREATE TABLE auth_sessions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash text NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX auth_sessions_user_idx ON auth_sessions (user_id, expires_at);

CREATE TABLE schools (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL,
    address text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE classes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id uuid REFERENCES schools(id) ON DELETE SET NULL,
    created_by uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    name text NOT NULL,
    level text NOT NULL,
    join_code_hash text NOT NULL UNIQUE,
    join_code_expires_at timestamptz,
    capacity integer CHECK (capacity IS NULL OR capacity > 0),
    closed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE class_teachers (
    class_id uuid NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    teacher_user_id uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (class_id, teacher_user_id)
);

CREATE TABLE class_memberships (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    class_id uuid NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    student_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status class_membership_status NOT NULL DEFAULT 'pending',
    requested_at timestamptz NOT NULL DEFAULT now(),
    decided_at timestamptz,
    decided_by uuid REFERENCES users(id) ON DELETE SET NULL,
    UNIQUE (class_id, student_user_id)
);

CREATE INDEX class_memberships_student_idx
    ON class_memberships (student_user_id, status);
CREATE INDEX class_memberships_requests_idx
    ON class_memberships (class_id, requested_at)
    WHERE status = 'pending';

-- +goose Down

DROP INDEX IF EXISTS class_memberships_requests_idx;
DROP INDEX IF EXISTS class_memberships_student_idx;
DROP TABLE IF EXISTS class_memberships;
DROP TABLE IF EXISTS class_teachers;
DROP TABLE IF EXISTS classes;
DROP TABLE IF EXISTS schools;
DROP INDEX IF EXISTS auth_sessions_user_idx;
DROP TABLE IF EXISTS auth_sessions;
DROP TYPE IF EXISTS class_membership_status;
