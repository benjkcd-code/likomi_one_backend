-- +goose Up

CREATE TABLE sac_documents (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    class_id uuid REFERENCES classes(id) ON DELETE SET NULL,
    title text NOT NULL,
    kind text NOT NULL,
    content text NOT NULL DEFAULT '',
    summary text NOT NULL DEFAULT '',
    file_id uuid REFERENCES files(id) ON DELETE SET NULL,
    synced_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT sac_documents_title_check
        CHECK (char_length(title) BETWEEN 1 AND 200),
    CONSTRAINT sac_documents_kind_check CHECK (kind IN ('cours', 'exercice'))
);

CREATE INDEX sac_documents_owner_idx
    ON sac_documents (owner_user_id, created_at DESC);
CREATE INDEX sac_documents_class_idx
    ON sac_documents (class_id) WHERE class_id IS NOT NULL;

CREATE TABLE sac_playlists (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT sac_playlists_name_check CHECK (char_length(name) BETWEEN 1 AND 80),
    UNIQUE (owner_user_id, name)
);

CREATE TABLE sac_playlist_documents (
    playlist_id uuid NOT NULL REFERENCES sac_playlists(id) ON DELETE CASCADE,
    document_id uuid NOT NULL REFERENCES sac_documents(id) ON DELETE CASCADE,
    sort_order integer NOT NULL DEFAULT 0,
    PRIMARY KEY (playlist_id, document_id)
);

-- +goose Down

DROP TABLE IF EXISTS sac_playlist_documents;
DROP TABLE IF EXISTS sac_playlists;
DROP INDEX IF EXISTS sac_documents_class_idx;
DROP INDEX IF EXISTS sac_documents_owner_idx;
DROP TABLE IF EXISTS sac_documents;
