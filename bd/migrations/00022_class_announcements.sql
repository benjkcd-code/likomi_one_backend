-- +goose Up

ALTER TYPE news_kind ADD VALUE IF NOT EXISTS 'late';
ALTER TYPE news_kind ADD VALUE IF NOT EXISTS 'homework';

ALTER TABLE news
    ADD COLUMN IF NOT EXISTS expires_at timestamptz;

-- +goose Down

ALTER TABLE news DROP COLUMN IF EXISTS expires_at;
