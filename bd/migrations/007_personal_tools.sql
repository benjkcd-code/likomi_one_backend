-- +goose Up

CREATE TABLE solo_timetable_entries (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    weekday smallint NOT NULL CHECK (weekday BETWEEN 1 AND 6),
    starts_at time NOT NULL,
    ends_at time NOT NULL,
    subject text NOT NULL,
    detail text,
    room text,
    is_recorded boolean NOT NULL DEFAULT false,
    CHECK (ends_at > starts_at)
);

CREATE INDEX solo_timetable_user_day_idx
    ON solo_timetable_entries (user_id, weekday, starts_at);

CREATE TABLE reminders (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title text NOT NULL,
    remind_at timestamptz NOT NULL,
    done boolean NOT NULL DEFAULT false,
    client_id text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, client_id)
);

CREATE TABLE recordings (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title text,
    audio_file_id uuid REFERENCES files(id) ON DELETE SET NULL,
    summary text,
    validated_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE recording_moments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    recording_id uuid NOT NULL REFERENCES recordings(id) ON DELETE CASCADE,
    file_id uuid REFERENCES files(id) ON DELETE SET NULL,
    marked_at_seconds integer CHECK (marked_at_seconds IS NULL OR marked_at_seconds >= 0),
    note text,
    sort_order integer NOT NULL DEFAULT 0
);

CREATE TABLE flashcards (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    chapter_id uuid REFERENCES syllabus_chapters(id) ON DELETE CASCADE,
    question text NOT NULL,
    answer text NOT NULL,
    next_review_at timestamptz,
    interval_days integer NOT NULL DEFAULT 0 CHECK (interval_days >= 0),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE flashcard_reviews (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    flashcard_id uuid NOT NULL REFERENCES flashcards(id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    knew boolean NOT NULL,
    reviewed_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX flashcards_due_idx ON flashcards (owner_user_id, next_review_at);

CREATE TABLE connectors (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider text NOT NULL,
    external_account_id text,
    encrypted_tokens bytea,
    token_expires_at timestamptz,
    last_synced_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, provider)
);

CREATE TABLE reports (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid REFERENCES users(id) ON DELETE SET NULL,
    message text NOT NULL,
    page text,
    device text,
    app_version text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE report_files (
    report_id uuid NOT NULL REFERENCES reports(id) ON DELETE CASCADE,
    file_id uuid NOT NULL REFERENCES files(id) ON DELETE CASCADE,
    PRIMARY KEY (report_id, file_id)
);

-- +goose Down

DROP TABLE IF EXISTS report_files;
DROP TABLE IF EXISTS reports;
DROP TABLE IF EXISTS connectors;
DROP INDEX IF EXISTS flashcards_due_idx;
DROP TABLE IF EXISTS flashcard_reviews;
DROP TABLE IF EXISTS flashcards;
DROP TABLE IF EXISTS recording_moments;
DROP TABLE IF EXISTS recordings;
DROP TABLE IF EXISTS reminders;
DROP INDEX IF EXISTS solo_timetable_user_day_idx;
DROP TABLE IF EXISTS solo_timetable_entries;
