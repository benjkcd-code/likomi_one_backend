-- name: GetClassContext :one
SELECT
    classes.id,
    classes.name,
    classes.level,
    classes.school_id,
    COALESCE(classes.join_code, '') AS join_code,
    COALESCE(schools.name, '') AS school_name
FROM classes
LEFT JOIN schools ON schools.id = classes.school_id
WHERE classes.id = sqlc.arg('class_id');

-- name: TeacherAssignedToSchool :one
SELECT EXISTS (
    SELECT 1
    FROM school_teachers
    WHERE school_teachers.teacher_user_id = sqlc.arg('teacher_user_id')
      AND school_teachers.school_id = sqlc.arg('school_id')
) AS assigned;

-- name: TeacherAttachedToClass :one
SELECT EXISTS (
    SELECT 1
    FROM class_teachers
    WHERE class_teachers.class_id = sqlc.arg('class_id')
      AND class_teachers.teacher_user_id = sqlc.arg('teacher_user_id')
) AS attached;

-- name: InsertClassSubject :execrows
INSERT INTO class_subjects (class_id, teacher_user_id, name, sort_order)
SELECT
    sqlc.arg('class_id'),
    sqlc.arg('teacher_user_id'),
    sqlc.arg('name'),
    COALESCE(
        (SELECT MAX(existing.sort_order) + 1
         FROM class_subjects AS existing
         WHERE existing.class_id = sqlc.arg('class_id')),
        0
    )
ON CONFLICT (class_id, name) DO NOTHING;

-- name: FindClassByJoinCodeHashForTeacher :one
SELECT
    classes.id,
    classes.name,
    classes.level,
    classes.school_id,
    COALESCE(classes.join_code, '') AS join_code,
    COALESCE(schools.name, '') AS school_name
FROM classes
LEFT JOIN schools ON schools.id = classes.school_id
WHERE classes.join_code_hash = sqlc.arg('join_code_hash')
  AND classes.closed_at IS NULL
  AND (classes.join_code_expires_at IS NULL OR classes.join_code_expires_at > now());
