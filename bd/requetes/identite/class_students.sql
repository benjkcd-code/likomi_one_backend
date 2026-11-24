-- name: ListClassStudents :many
SELECT
    class_memberships.student_user_id,
    users.first_name,
    users.last_name,
    users.gender,
    users.birth_date,
    class_memberships.requested_at,
    class_memberships.decided_at
FROM class_memberships
JOIN users ON users.id = class_memberships.student_user_id
JOIN classes ON classes.id = class_memberships.class_id
WHERE class_memberships.class_id = sqlc.arg('class_id')
  AND class_memberships.status = 'active'
  AND (
      EXISTS (
          SELECT 1 FROM class_teachers
          WHERE class_teachers.class_id = classes.id
            AND class_teachers.teacher_user_id = sqlc.arg('teacher_user_id')
      )
      OR EXISTS (
          SELECT 1 FROM class_subjects
          WHERE class_subjects.class_id = classes.id
            AND class_subjects.teacher_user_id = sqlc.arg('teacher_user_id')
      )
  )
ORDER BY users.last_name, users.first_name, class_memberships.student_user_id;
