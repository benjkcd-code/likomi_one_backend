-- +goose Up

CREATE TYPE account_role AS ENUM ('student', 'teacher', 'parent', 'solo');

CREATE TABLE users (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    first_name text NOT NULL,
    last_name text NOT NULL,
    phone text,
    email text,
    birth_date date,
    terms_accepted_at timestamptz,
    profile_file_id uuid,
    public_link_code_hash text UNIQUE,
    public_link_code_expires_at timestamptz,
    deleted_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (phone IS NOT NULL OR email IS NOT NULL),
    CHECK (public_link_code_hash IS NOT NULL OR public_link_code_expires_at IS NULL)
);

CREATE UNIQUE INDEX users_phone_unique ON users (phone) WHERE phone IS NOT NULL;
CREATE UNIQUE INDEX users_email_unique ON users (lower(email)) WHERE email IS NOT NULL;

CREATE TABLE user_roles (
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role account_role NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, role)
);

CREATE TABLE student_preferences (
    user_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    last_subject_id uuid,
    learning_style jsonb NOT NULL DEFAULT '{}'::jsonb,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE files (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
    storage_key text NOT NULL UNIQUE,
    original_name text NOT NULL,
    mime_type text NOT NULL,
    size_bytes bigint NOT NULL CHECK (size_bytes >= 0),
    created_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE users
    ADD CONSTRAINT users_profile_file_fk
    FOREIGN KEY (profile_file_id) REFERENCES files(id) ON DELETE SET NULL;

-- +goose Down

ALTER TABLE users DROP CONSTRAINT IF EXISTS users_profile_file_fk;
DROP TABLE IF EXISTS student_preferences;
DROP TABLE IF EXISTS user_roles;
DROP TABLE IF EXISTS files;
DROP INDEX IF EXISTS users_email_unique;
DROP INDEX IF EXISTS users_phone_unique;
DROP TABLE IF EXISTS users;
DROP TYPE IF EXISTS account_role;