-- +goose Up

CREATE TABLE teacher_registration_codes (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code_hash text NOT NULL UNIQUE CHECK (code_hash ~ '^[0-9a-f]{64}$'),
    school_id uuid NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL,
    redeemed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX teacher_registration_codes_school_idx
    ON teacher_registration_codes (school_id, expires_at)
    WHERE redeemed_at IS NULL;

CREATE TABLE teacher_registration_redemptions (
    code_id uuid PRIMARY KEY REFERENCES teacher_registration_codes(id) ON DELETE CASCADE,
    teacher_user_id uuid NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    redeemed_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE school_teachers (
    school_id uuid NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    teacher_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (school_id, teacher_user_id)
);

-- +goose Down

DROP TABLE IF EXISTS school_teachers;
DROP TABLE IF EXISTS teacher_registration_redemptions;
DROP INDEX IF EXISTS teacher_registration_codes_school_idx;
DROP TABLE IF EXISTS teacher_registration_codes;
