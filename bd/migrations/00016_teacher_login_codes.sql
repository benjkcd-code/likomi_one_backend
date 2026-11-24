-- +goose Up

CREATE TABLE teacher_login_codes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    code_hash text NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT teacher_login_codes_hash_check
        CHECK (code_hash ~ '^[0-9a-f]{64}$')
);

CREATE INDEX teacher_login_codes_user_idx
    ON teacher_login_codes (user_id, created_at DESC);

-- +goose Down

DROP INDEX IF EXISTS teacher_login_codes_user_idx;
DROP TABLE IF EXISTS teacher_login_codes;
