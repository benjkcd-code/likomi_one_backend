-- +goose Up

CREATE TABLE class_feed_versions (
    class_id uuid NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    scope text NOT NULL CHECK (scope IN ('notes', 'documents', 'chapters', 'agenda')),
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (class_id, scope)
);

CREATE INDEX class_feed_versions_class_idx
    ON class_feed_versions (class_id);

CREATE TABLE class_feed_tombstones (
    class_id uuid NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    scope text NOT NULL CHECK (scope IN ('notes', 'documents', 'chapters', 'agenda')),
    entity_id uuid NOT NULL,
    deleted_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (class_id, scope, entity_id)
);

CREATE INDEX class_feed_tombstones_class_scope_deleted_idx
    ON class_feed_tombstones (class_id, scope, deleted_at DESC);

INSERT INTO class_feed_versions (class_id, scope)
SELECT DISTINCT cm.class_id, scope.scope
FROM class_memberships cm
CROSS JOIN (
    VALUES ('notes'), ('documents'), ('chapters'), ('agenda')
) AS scope(scope)
WHERE cm.status = 'active';

-- +goose Down

DROP TABLE IF EXISTS class_feed_tombstones;
DROP TABLE IF EXISTS class_feed_versions;
