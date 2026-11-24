-- name: ListSchools :many
SELECT id, name
FROM schools
ORDER BY name, id;

-- name: GetSchool :one
SELECT id, name
FROM schools
WHERE schools.id = sqlc.arg('school_id');

-- name: ListAdminTeachers :many
SELECT
    users.id,
    users.first_name,
    users.last_name,
    COALESCE(users.phone, '') AS phone,
    COALESCE(users.email, '') AS email,
    users.created_at
FROM users
JOIN user_roles ON user_roles.user_id = users.id
    AND user_roles.role = 'teacher'
WHERE users.deleted_at IS NULL
ORDER BY users.last_name, users.first_name, users.id;

-- name: CreateAdminTeacherRegistrationCode :exec
INSERT INTO teacher_registration_codes (code_hash, school_id, expires_at)
VALUES (
    sqlc.arg('code_hash'),
    sqlc.arg('school_id'),
    sqlc.arg('expires_at')
);
