-- +goose Up

CREATE TABLE login_codes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    contact text NOT NULL,
    code_hash text NOT NULL,
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    failed_attempts integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT login_codes_hash_check CHECK (code_hash ~ '^[0-9a-f]{64}$'),
    CONSTRAINT login_codes_attempts_check CHECK (failed_attempts >= 0)
);

CREATE INDEX login_codes_contact_idx
    ON login_codes (contact, created_at DESC);
CREATE INDEX login_codes_user_idx
    ON login_codes (user_id, created_at DESC);

-- +goose Down

DROP INDEX IF EXISTS login_codes_user_idx;
DROP INDEX IF EXISTS login_codes_contact_idx;
DROP TABLE IF EXISTS login_codes;
