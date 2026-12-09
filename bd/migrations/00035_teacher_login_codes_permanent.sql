-- +goose Up

DELETE FROM teacher_login_codes older
USING teacher_login_codes newer
WHERE older.user_id = newer.user_id
  AND (
      older.created_at < newer.created_at
      OR (older.created_at = newer.created_at AND older.id < newer.id)
  );

ALTER TABLE teacher_login_codes
    ADD CONSTRAINT teacher_login_codes_user_id_key UNIQUE (user_id);

ALTER TABLE teacher_login_codes
    DROP COLUMN expires_at,
    DROP COLUMN consumed_at;

-- +goose Down

ALTER TABLE teacher_login_codes
    DROP CONSTRAINT teacher_login_codes_user_id_key;

ALTER TABLE teacher_login_codes
    ADD COLUMN expires_at timestamptz,
    ADD COLUMN consumed_at timestamptz;
