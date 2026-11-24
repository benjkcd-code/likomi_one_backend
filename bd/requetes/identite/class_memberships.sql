-- name: ConsumeStudentJoinToken :one
UPDATE student_join_tokens
SET consumed_at = now()
WHERE student_join_tokens.token_hash = sqlc.arg('token_hash')
  AND student_join_tokens.consumed_at IS NULL
  AND student_join_tokens.expires_at > now()
RETURNING user_id;

-- name: FindClassByJoinCodeHash :one
SELECT
    classes.id,
    classes.name,
    classes.level,
    classes.capacity,
    classes.closed_at,
    classes.join_code_expires_at,
    COALESCE(schools.name, '') AS school_name,
    (
        SELECT count(*)::bigint
        FROM class_memberships
        WHERE class_memberships.class_id = classes.id
          AND class_memberships.status = 'active'
    ) AS active_students
FROM classes
LEFT JOIN schools ON schools.id = classes.school_id
WHERE classes.join_code_hash = sqlc.arg('join_code_hash');

-- name: GetClassMembershipStatus :one
SELECT class_memberships.status
FROM class_memberships
WHERE class_memberships.class_id = sqlc.arg('class_id')
  AND class_memberships.student_user_id = sqlc.arg('student_user_id');

-- name: ActivateClassMembership :one
INSERT INTO class_memberships (class_id, student_user_id, status, decided_at)
VALUES (sqlc.arg('class_id'), sqlc.arg('student_user_id'), 'active', now())
ON CONFLICT (class_id, student_user_id) DO UPDATE
SET status = 'active',
    decided_at = now(),
    decided_by = NULL
WHERE class_memberships.status <> 'active'
RETURNING status, requested_at;

-- name: ListClassJoinRequests :many
SELECT
    class_memberships.student_user_id,
    users.first_name,
    users.last_name,
    class_memberships.requested_at
FROM class_memberships
JOIN users ON users.id = class_memberships.student_user_id
WHERE class_memberships.class_id = sqlc.arg('class_id')
  AND class_memberships.status = 'pending'
ORDER BY class_memberships.requested_at, class_memberships.student_user_id;

-- name: DecideClassMembership :execrows
UPDATE class_memberships
SET status = sqlc.arg('status')::class_membership_status,
    decided_at = now(),
    decided_by = sqlc.arg('decided_by')
WHERE class_memberships.class_id = sqlc.arg('class_id')
  AND class_memberships.student_user_id = sqlc.arg('student_user_id')
  AND class_memberships.status = 'pending';
