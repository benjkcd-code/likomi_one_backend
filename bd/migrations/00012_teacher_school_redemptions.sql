-- +goose Up

CREATE TABLE teacher_school_redemptions (
    code_id uuid PRIMARY KEY REFERENCES teacher_registration_codes(id) ON DELETE CASCADE,
    teacher_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    redeemed_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX teacher_school_redemptions_teacher_idx
    ON teacher_school_redemptions (teacher_user_id, redeemed_at DESC);

-- +goose Down

DROP INDEX IF EXISTS teacher_school_redemptions_teacher_idx;
DROP TABLE IF EXISTS teacher_school_redemptions;
