-- +goose Up

ALTER TABLE reminders
    ADD COLUMN version integer NOT NULL DEFAULT 1 CHECK (version > 0),
    ADD COLUMN deleted_at timestamptz;

UPDATE reminders
SET client_id = 'legacy-' || id::text
WHERE client_id IS NULL;

ALTER TABLE reminders
    ALTER COLUMN client_id SET NOT NULL;

CREATE TABLE sync_user_cursors (
    user_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    cursor bigint NOT NULL DEFAULT 0 CHECK (cursor >= 0)
);

CREATE TABLE sync_changes (
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    cursor bigint NOT NULL CHECK (cursor > 0),
    entity_type text NOT NULL,
    entity_id uuid NOT NULL,
    operation text NOT NULL CHECK (operation IN ('upsert', 'delete')),
    version integer NOT NULL CHECK (version > 0),
    payload jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, cursor)
);

CREATE INDEX sync_changes_entity_idx
    ON sync_changes (user_id, entity_type, cursor);

CREATE TABLE sync_operation_receipts (
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    operation_id uuid NOT NULL,
    request_hash bytea NOT NULL CHECK (octet_length(request_hash) = 32),
    response jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, operation_id)
);

WITH numbered AS (
    SELECT
        user_id,
        id,
        row_number() OVER (PARTITION BY user_id ORDER BY updated_at, id) AS cursor,
        version,
        jsonb_build_object(
            'id', id,
            'client_id', client_id,
            'title', title,
            'remind_at', remind_at,
            'done', done,
            'version', version,
            'updated_at', updated_at,
            'deleted_at', deleted_at
        ) AS payload
    FROM reminders
)
INSERT INTO sync_changes (
    user_id, cursor, entity_type, entity_id, operation, version, payload
)
SELECT user_id, cursor, 'reminder', id, 'upsert', version, payload
FROM numbered;

INSERT INTO sync_user_cursors (user_id, cursor)
SELECT user_id, max(cursor)
FROM sync_changes
GROUP BY user_id;

-- +goose Down

DROP TABLE IF EXISTS sync_operation_receipts;
DROP INDEX IF EXISTS sync_changes_entity_idx;
DROP TABLE IF EXISTS sync_changes;
DROP TABLE IF EXISTS sync_user_cursors;

ALTER TABLE reminders
    ALTER COLUMN client_id DROP NOT NULL,
    DROP COLUMN deleted_at,
    DROP COLUMN version;
