-- +goose Up

ALTER TABLE users
    ADD COLUMN gender text,
    ADD CONSTRAINT users_gender_check
        CHECK (gender IS NULL OR gender IN ('male', 'female'));

-- +goose Down

ALTER TABLE users
    DROP CONSTRAINT IF EXISTS users_gender_check,
    DROP COLUMN IF EXISTS gender;
