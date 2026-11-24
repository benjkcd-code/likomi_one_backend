-- name: GetUser :one
SELECT
    id,
    first_name,
    last_name,
    phone,
    email,
    gender,
    birth_date,
    terms_accepted_at,
    profile_file_id,
    deleted_at,
    created_at,
    updated_at
FROM users
WHERE id = $1;

-- name: CreateStudentAccount :one
WITH new_user AS (
    INSERT INTO users (
        first_name,
        last_name,
        phone,
        email,
        gender,
        birth_date,
        terms_accepted_at
    )
    VALUES (
        sqlc.arg('first_name'),
        sqlc.arg('last_name'),
        sqlc.arg('phone'),
        sqlc.arg('email'),
        sqlc.arg('gender'),
        sqlc.arg('birth_date'),
        sqlc.arg('terms_accepted_at')
    )
    RETURNING id, created_at
),
assigned_role AS (
    INSERT INTO user_roles (user_id, role)
    SELECT id, 'student'::account_role
    FROM new_user
    RETURNING user_id
)
SELECT new_user.id, new_user.created_at
FROM new_user
JOIN assigned_role ON assigned_role.user_id = new_user.id;

-- name: CreateStudentJoinToken :exec
INSERT INTO student_join_tokens (user_id, token_hash, expires_at)
VALUES (
    sqlc.arg('user_id'),
    sqlc.arg('token_hash'),
    sqlc.arg('expires_at')
);

-- name: CreateTeacherAccountWithCode :one
WITH consumed_code AS (
    UPDATE teacher_registration_codes AS code
    SET redeemed_at = now()
    WHERE code.code_hash = $1
      AND code.redeemed_at IS NULL
      AND code.expires_at > now()
    RETURNING code.id, code.school_id
),
new_user AS (
    INSERT INTO users (
        first_name,
        last_name,
        phone,
        email,
        birth_date,
        terms_accepted_at
    )
    SELECT $2, $3, $4, $5, $6, $7
    FROM consumed_code
    RETURNING id, created_at
),
record_redemption AS (
    INSERT INTO teacher_registration_redemptions (code_id, teacher_user_id)
    SELECT consumed_code.id, new_user.id
    FROM consumed_code
    CROSS JOIN new_user
    RETURNING code_id
),
assigned_role AS (
    INSERT INTO user_roles (user_id, role)
    SELECT id, 'teacher'::account_role
    FROM new_user
    RETURNING user_id
),
assigned_school AS (
    INSERT INTO school_teachers (school_id, teacher_user_id)
    SELECT consumed_code.school_id, new_user.id
    FROM consumed_code
    CROSS JOIN new_user
    RETURNING teacher_user_id
),
created_session AS (
    INSERT INTO auth_sessions (user_id, token_hash, expires_at)
    SELECT id, $8, $9
    FROM new_user
    RETURNING user_id
)
SELECT new_user.id, new_user.created_at, consumed_code.school_id, schools.name AS school_name
FROM new_user
JOIN consumed_code ON true
JOIN schools ON schools.id = consumed_code.school_id
JOIN record_redemption ON record_redemption.code_id = consumed_code.id
JOIN assigned_role ON assigned_role.user_id = new_user.id
JOIN assigned_school ON assigned_school.teacher_user_id = new_user.id
JOIN created_session ON created_session.user_id = new_user.id;

-- name: CreateTeacherRegistrationCode :exec
INSERT INTO teacher_registration_codes (code_hash, school_id, expires_at)
VALUES ($1, $2, $3);

-- name: AddTeacherSchoolWithCode :one
WITH consumed_code AS (
    UPDATE teacher_registration_codes AS code
    SET redeemed_at = now()
    WHERE code.code_hash = sqlc.arg('code_hash')
      AND code.redeemed_at IS NULL
      AND code.expires_at > now()
    RETURNING code.id, code.school_id
),
record_redemption AS (
    INSERT INTO teacher_school_redemptions (code_id, teacher_user_id)
    SELECT consumed_code.id, sqlc.arg('teacher_user_id')
    FROM consumed_code
    RETURNING code_id
),
assigned_school AS (
    INSERT INTO school_teachers (school_id, teacher_user_id)
    SELECT consumed_code.school_id, sqlc.arg('teacher_user_id')
    FROM consumed_code
    JOIN record_redemption ON record_redemption.code_id = consumed_code.id
    RETURNING school_id
)
SELECT schools.id, schools.name
FROM assigned_school
JOIN schools ON schools.id = assigned_school.school_id;

-- name: ListTeacherSchools :many
SELECT schools.id, schools.name
FROM school_teachers
JOIN schools ON schools.id = school_teachers.school_id
WHERE school_teachers.teacher_user_id = sqlc.arg('teacher_user_id')
ORDER BY schools.name, schools.id;

-- name: ListTeacherDashboardClasses :many
WITH teacher_classes AS (
    SELECT class_teachers.class_id
    FROM class_teachers
    WHERE class_teachers.teacher_user_id = $1
    UNION
    SELECT class_subjects.class_id
    FROM class_subjects
    WHERE class_subjects.teacher_user_id = $1
)
SELECT
    classes.id,
    classes.name,
    classes.level,
    COALESCE(schools.name, '') AS school_name,
    count(DISTINCT class_memberships.student_user_id)::bigint AS student_count,
    (count(DISTINCT class_memberships.student_user_id)
        FILTER (WHERE users.gender = 'male'))::bigint AS male_count,
    (count(DISTINCT class_memberships.student_user_id)
        FILTER (WHERE users.gender = 'female'))::bigint AS female_count
FROM teacher_classes
JOIN classes ON classes.id = teacher_classes.class_id
LEFT JOIN schools ON schools.id = classes.school_id
LEFT JOIN class_memberships
    ON class_memberships.class_id = classes.id
    AND class_memberships.status = 'active'
LEFT JOIN users ON users.id = class_memberships.student_user_id
WHERE classes.closed_at IS NULL
GROUP BY classes.id, schools.name
ORDER BY schools.name, classes.level, classes.name;

-- name: ListTeacherDashboardLessons :many
WITH teacher_classes AS (
    SELECT class_teachers.class_id
    FROM class_teachers
    WHERE class_teachers.teacher_user_id = $1
    UNION
    SELECT class_subjects.class_id
    FROM class_subjects
    WHERE class_subjects.teacher_user_id = $1
)
SELECT
    lessons.id,
    lessons.title,
    lessons.starts_at,
    lessons.ends_at,
    COALESCE(lessons.room, '') AS room,
    classes.name AS class_name,
    class_subjects.name AS subject_name,
    COALESCE(schools.name, '') AS school_name,
    lessons.status::text AS lesson_status
FROM teacher_classes
JOIN classes ON classes.id = teacher_classes.class_id
JOIN class_subjects ON class_subjects.class_id = classes.id
JOIN lessons ON lessons.class_subject_id = class_subjects.id
LEFT JOIN schools ON schools.id = classes.school_id
WHERE classes.closed_at IS NULL
  AND lessons.status <> 'cancelled'
  AND lessons.starts_at >= (sqlc.arg('day')::date::timestamp AT TIME ZONE 'Africa/Brazzaville')
  AND lessons.starts_at < ((sqlc.arg('day')::date + 1)::timestamp AT TIME ZONE 'Africa/Brazzaville')
ORDER BY lessons.starts_at, lessons.id;

-- name: ListStudentDashboardLessons :many
WITH student_classes AS (
    SELECT class_memberships.class_id
    FROM class_memberships
    JOIN classes ON classes.id = class_memberships.class_id
    WHERE class_memberships.student_user_id = sqlc.arg('student_user_id')
      AND class_memberships.status = 'active'
      AND classes.closed_at IS NULL
)
SELECT
    lessons.id,
    lessons.title,
    lessons.starts_at,
    lessons.ends_at,
    COALESCE(lessons.room, '') AS room,
    classes.name AS class_name,
    class_subjects.name AS subject_name,
    COALESCE(schools.name, '') AS school_name,
    lessons.status::text AS lesson_status
FROM student_classes
JOIN classes ON classes.id = student_classes.class_id
JOIN class_subjects ON class_subjects.class_id = classes.id
JOIN lessons ON lessons.class_subject_id = class_subjects.id
LEFT JOIN schools ON schools.id = classes.school_id
WHERE lessons.status <> 'cancelled'
  AND lessons.starts_at >= (sqlc.arg('day')::date::timestamp AT TIME ZONE 'Africa/Brazzaville')
  AND lessons.starts_at < ((sqlc.arg('day')::date + 1)::timestamp AT TIME ZONE 'Africa/Brazzaville')
ORDER BY lessons.starts_at, lessons.id;

-- name: CreateTeacherClass :one
WITH teacher_school AS (
    SELECT school_teachers.school_id
    FROM school_teachers
    WHERE school_teachers.teacher_user_id = sqlc.arg('teacher_user_id')
      AND school_teachers.school_id = sqlc.arg('school_id')
),
created_class AS (
    INSERT INTO classes (
        school_id,
        created_by,
        name,
        level,
        join_code_hash,
        join_code_expires_at,
        join_code
    )
    SELECT
        teacher_school.school_id,
        sqlc.arg('teacher_user_id'),
        sqlc.arg('name'),
        sqlc.arg('level'),
        sqlc.arg('join_code_hash'),
        sqlc.arg('join_code_expires_at'),
        sqlc.arg('join_code')
    FROM teacher_school
    RETURNING id, school_id, name, level
),
assigned_teacher AS (
    INSERT INTO class_teachers (class_id, teacher_user_id)
    SELECT created_class.id, sqlc.arg('teacher_user_id')
    FROM created_class
    RETURNING class_id
),
created_subject AS (
    INSERT INTO class_subjects (class_id, teacher_user_id, name)
    SELECT created_class.id, sqlc.arg('teacher_user_id'), sqlc.arg('subject_name')
    FROM created_class
    RETURNING class_id, name
)
SELECT
    created_class.id,
    created_class.name,
    created_class.level,
    schools.name AS school_name,
    created_subject.name AS subject_name
FROM created_class
JOIN assigned_teacher ON assigned_teacher.class_id = created_class.id
JOIN created_subject ON created_subject.class_id = created_class.id
JOIN schools ON schools.id = created_class.school_id;

-- name: GetUserRoles :one
SELECT
    users.id,
    COALESCE(
        array_agg(user_roles.role::text ORDER BY user_roles.role)
            FILTER (WHERE user_roles.role IS NOT NULL),
        ARRAY[]::text[]
    )::text[] AS roles
FROM users
LEFT JOIN user_roles ON user_roles.user_id = users.id
WHERE users.id = $1
GROUP BY users.id;

-- name: AssignUserRole :exec
INSERT INTO user_roles (user_id, role)
VALUES ($1, $2);

-- name: GetStudentPreferences :one
SELECT user_id, last_subject_id, learning_style, updated_at
FROM student_preferences
WHERE user_id = $1;

-- name: SaveStudentPreferences :exec
INSERT INTO student_preferences (user_id, last_subject_id, learning_style, updated_at)
VALUES ($1, $2, $3, now())
ON CONFLICT (user_id) DO UPDATE
SET last_subject_id = EXCLUDED.last_subject_id,
    learning_style = EXCLUDED.learning_style,
    updated_at = now();

-- name: ListUserSessions :many
SELECT id, user_id, expires_at, revoked_at, created_at
FROM auth_sessions
WHERE user_id = $1
ORDER BY created_at DESC, id;

-- name: GetSessionByTokenHash :one
SELECT id, user_id, expires_at, revoked_at, created_at
FROM auth_sessions
WHERE token_hash = $1;

-- name: RevokeUserSession :execrows
UPDATE auth_sessions
SET revoked_at = COALESCE(revoked_at, now())
WHERE id = $1 AND user_id = $2;
