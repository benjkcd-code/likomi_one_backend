-- +goose Up

CREATE TYPE news_kind AS ENUM ('room_change', 'test', 'administration', 'meeting', 'general');

CREATE TABLE stored_documents (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    file_id uuid NOT NULL REFERENCES files(id) ON DELETE CASCADE,
    folder text NOT NULL,
    class_subject_id uuid REFERENCES class_subjects(id) ON DELETE SET NULL,
    uploaded_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE news (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    author_user_id uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    kind news_kind NOT NULL DEFAULT 'general',
    title text NOT NULL,
    body text NOT NULL,
    urgent boolean NOT NULL DEFAULT false,
    updates_notebook boolean NOT NULL DEFAULT false,
    old_room text,
    new_room text,
    starts_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE news_targets (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    news_id uuid NOT NULL REFERENCES news(id) ON DELETE CASCADE,
    class_id uuid REFERENCES classes(id) ON DELETE CASCADE,
    user_id uuid REFERENCES users(id) ON DELETE CASCADE,
    role account_role,
    CHECK ((class_id IS NULL) <> (user_id IS NULL))
);

CREATE INDEX news_targets_class_idx ON news_targets (class_id) WHERE class_id IS NOT NULL;
CREATE INDEX news_targets_user_idx ON news_targets (user_id) WHERE user_id IS NOT NULL;

CREATE TABLE news_files (
    news_id uuid NOT NULL REFERENCES news(id) ON DELETE CASCADE,
    file_id uuid NOT NULL REFERENCES files(id) ON DELETE CASCADE,
    sort_order integer NOT NULL DEFAULT 0,
    PRIMARY KEY (news_id, file_id)
);

CREATE TABLE news_reads (
    news_id uuid NOT NULL REFERENCES news(id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    read_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (news_id, user_id)
);

CREATE TABLE notifications (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    target text NOT NULL CHECK (target IN (
        'attendance', 'news', 'session', 'homework', 'test',
        'endOfClass', 'pendingStudents', 'prepare'
    )),
    target_id text,
    title text NOT NULL,
    body text NOT NULL,
    read_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX notifications_user_unread_idx
    ON notifications (user_id, created_at DESC) WHERE read_at IS NULL;

CREATE TABLE push_devices (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider text NOT NULL DEFAULT 'fcm',
    device_token text NOT NULL UNIQUE,
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE notification_settings (
    user_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    homework boolean NOT NULL DEFAULT true,
    news boolean NOT NULL DEFAULT true,
    room_changes boolean NOT NULL DEFAULT true,
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down

DROP TABLE IF EXISTS notification_settings;
DROP TABLE IF EXISTS push_devices;
DROP INDEX IF EXISTS notifications_user_unread_idx;
DROP TABLE IF EXISTS notifications;
DROP TABLE IF EXISTS news_reads;
DROP TABLE IF EXISTS news_files;
DROP INDEX IF EXISTS news_targets_user_idx;
DROP INDEX IF EXISTS news_targets_class_idx;
DROP TABLE IF EXISTS news_targets;
DROP TABLE IF EXISTS news;
DROP TABLE IF EXISTS stored_documents;
DROP TYPE IF EXISTS news_kind;
