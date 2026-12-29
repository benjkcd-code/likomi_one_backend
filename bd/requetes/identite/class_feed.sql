-- name: ListStudentClassFeedVersions :many
SELECT
    class_memberships.class_id,
    class_memberships.feed_revision AS membership_revision,
    feeds.scope::text AS scope,
    COALESCE(class_feed_versions.revision, 0)::bigint AS revision,
    COALESCE(
        class_feed_versions.updated_at,
        class_memberships.requested_at
    ) AS updated_at
FROM class_memberships
CROSS JOIN unnest(ARRAY['notes', 'documents', 'chapters', 'agenda']::text[]) AS feeds(scope)
LEFT JOIN class_feed_versions
  ON class_feed_versions.class_id = class_memberships.class_id
 AND class_feed_versions.scope = feeds.scope
WHERE class_memberships.student_user_id = sqlc.arg('student_user_id')
  AND class_memberships.status = 'active';

-- name: ListStudentClassFeedTombstones :many
SELECT
    class_feed_tombstones.class_id,
    class_feed_tombstones.scope,
    class_feed_tombstones.entity_id,
    class_feed_tombstones.deleted_at
FROM class_feed_tombstones
JOIN class_memberships
  ON class_memberships.class_id = class_feed_tombstones.class_id
 AND class_memberships.student_user_id = sqlc.arg('student_user_id')
 AND class_memberships.status = 'active'
ORDER BY class_feed_tombstones.deleted_at DESC, class_feed_tombstones.entity_id;
