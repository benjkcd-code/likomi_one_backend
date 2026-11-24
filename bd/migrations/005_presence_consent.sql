-- +goose Up

CREATE TYPE consent_status AS ENUM ('pending', 'accepted', 'refused', 'not_my_child');
CREATE TYPE attendance_status AS ENUM ('present', 'late', 'absent');

CREATE TABLE attendance_sessions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    lesson_id uuid NOT NULL UNIQUE REFERENCES lessons(id) ON DELETE CASCADE,
    opened_by uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    code_hash text NOT NULL,
    expires_at timestamptz NOT NULL,
    closed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE attendance_records (
    attendance_session_id uuid NOT NULL REFERENCES attendance_sessions(id) ON DELETE CASCADE,
    student_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status attendance_status NOT NULL,
    signed_at timestamptz,
    marked_by uuid REFERENCES users(id) ON DELETE SET NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (attendance_session_id, student_user_id)
);

CREATE TABLE absences (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    attendance_session_id uuid NOT NULL,
    student_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    reason text,
    document_file_id uuid,
    justified_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (attendance_session_id, student_user_id)
        REFERENCES attendance_records(attendance_session_id, student_user_id)
        ON DELETE CASCADE
);

CREATE TABLE parental_consents (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    child_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    parent_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
    parent_contact text NOT NULL,
    relation text,
    status consent_status NOT NULL DEFAULT 'pending',
    invite_token_hash text UNIQUE,
    requested_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz,
    responded_at timestamptz,
    reminder_sent_at timestamptz
);

CREATE INDEX parental_consents_child_idx
    ON parental_consents (child_user_id, status);

CREATE TABLE parent_child_links (
    parent_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    child_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    relation text,
    consent_id uuid REFERENCES parental_consents(id) ON DELETE SET NULL,
    linked_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (parent_user_id, child_user_id),
    CHECK (parent_user_id <> child_user_id)
);

ALTER TABLE absences
    ADD CONSTRAINT absences_document_file_fk
    FOREIGN KEY (document_file_id) REFERENCES files(id) ON DELETE SET NULL;

-- +goose Down

ALTER TABLE absences DROP CONSTRAINT IF EXISTS absences_document_file_fk;
DROP INDEX IF EXISTS parental_consents_child_idx;
DROP TABLE IF EXISTS parent_child_links;
DROP TABLE IF EXISTS absences;
DROP TABLE IF EXISTS attendance_records;
DROP TABLE IF EXISTS attendance_sessions;
DROP TABLE IF EXISTS parental_consents;
DROP TYPE IF EXISTS attendance_status;
DROP TYPE IF EXISTS consent_status;
