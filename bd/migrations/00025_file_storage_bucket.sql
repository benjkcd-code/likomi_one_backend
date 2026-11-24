-- +goose Up

ALTER TABLE files
    ADD COLUMN storage_bucket text NOT NULL DEFAULT 'sac';

-- +goose Down

ALTER TABLE files
    DROP COLUMN IF EXISTS storage_bucket;
