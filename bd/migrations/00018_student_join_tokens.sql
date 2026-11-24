-- +goose Up

CREATE TABLE student_join_tokens (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash text NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT student_join_tokens_hash_check
        CHECK (token_hash ~ '^[0-9a-f]{64}$')
);

CREATE INDEX student_join_tokens_user_idx
    ON student_join_tokens (user_id, created_at DESC);

-- +goose Down

DROP INDEX IF EXISTS student_join_tokens_user_idx;
DROP TABLE IF EXISTS student_join_tokens;
