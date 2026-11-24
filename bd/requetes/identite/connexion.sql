-- name: FindLoginUserByContact :one
SELECT
    users.id,
    users.first_name,
    users.last_name,
    COALESCE(users.phone, '') AS phone,
    COALESCE(users.email, '') AS email,
    to_char(users.birth_date, 'YYYY-MM-DD') AS birth_date,
    COALESCE(
        array_agg(user_roles.role::text ORDER BY user_roles.role)
            FILTER (WHERE user_roles.role IS NOT NULL),
        ARRAY[]::text[]
    )::text[] AS roles
FROM users
LEFT JOIN user_roles ON user_roles.user_id = users.id
WHERE users.deleted_at IS NULL
  AND (
      users.phone = sqlc.arg('contact')
      OR lower(users.email) = lower(sqlc.arg('contact'))
  )
GROUP BY users.id;

-- name: CreateLoginCode :one
INSERT INTO login_codes (user_id, contact, code_hash, expires_at)
VALUES (
    sqlc.arg('user_id'),
    sqlc.arg('contact'),
    sqlc.arg('code_hash'),
    sqlc.arg('expires_at')
)
RETURNING id;

-- name: GetActiveLoginCode :one
SELECT id, user_id, code_hash, expires_at, failed_attempts
FROM login_codes
WHERE login_codes.contact = sqlc.arg('contact')
  AND login_codes.consumed_at IS NULL
ORDER BY login_codes.created_at DESC
LIMIT 1;

-- name: IncrementLoginCodeAttempts :execrows
UPDATE login_codes
SET failed_attempts = failed_attempts + 1
WHERE login_codes.id = sqlc.arg('code_id')
  AND login_codes.failed_attempts < sqlc.arg('max_attempts')
  AND login_codes.consumed_at IS NULL
  AND login_codes.expires_at > now();

-- name: ConsumeLoginCode :execrows
UPDATE login_codes
SET consumed_at = now()
WHERE login_codes.id = sqlc.arg('code_id')
  AND login_codes.consumed_at IS NULL
  AND login_codes.expires_at > now();

-- name: DeleteExpiredLoginCodes :execrows
DELETE FROM login_codes
WHERE login_codes.expires_at < now() - interval '1 day'
   OR login_codes.consumed_at < now() - interval '1 day';

-- name: CreateLoginSession :one
INSERT INTO auth_sessions (user_id, token_hash, expires_at)
VALUES (sqlc.arg('user_id'), sqlc.arg('token_hash'), sqlc.arg('expires_at'))
RETURNING id, expires_at, created_at;

-- name: GetLoginUserSchool :one
SELECT schools.id, schools.name
FROM school_teachers
JOIN schools ON schools.id = school_teachers.school_id
WHERE school_teachers.teacher_user_id = sqlc.arg('teacher_user_id')
ORDER BY schools.name, schools.id
LIMIT 1;

-- name: CreateTeacherLoginCode :exec
INSERT INTO teacher_login_codes (user_id, code_hash, expires_at)
VALUES (
    sqlc.arg('user_id'),
    sqlc.arg('code_hash'),
    sqlc.arg('expires_at')
);

-- name: ConsumeTeacherLoginCode :one
UPDATE teacher_login_codes
SET consumed_at = now()
WHERE teacher_login_codes.code_hash = sqlc.arg('code_hash')
  AND teacher_login_codes.consumed_at IS NULL
  AND teacher_login_codes.expires_at > now()
RETURNING user_id;

-- name: FindLoginUserByID :one
SELECT
    users.id,
    users.first_name,
    users.last_name,
    COALESCE(users.phone, '') AS phone,
    COALESCE(users.email, '') AS email,
    to_char(users.birth_date, 'YYYY-MM-DD') AS birth_date,
    COALESCE(
        array_agg(user_roles.role::text ORDER BY user_roles.role)
            FILTER (WHERE user_roles.role IS NOT NULL),
        ARRAY[]::text[]
    )::text[] AS roles
FROM users
LEFT JOIN user_roles ON user_roles.user_id = users.id
WHERE users.id = sqlc.arg('user_id')
GROUP BY users.id;
