-- name: ListTeacherClassAttendance :many
SELECT attendance.student_user_id, attendance.status
FROM teacher_class_attendance_records AS attendance
JOIN class_memberships
  ON class_memberships.class_id = attendance.class_id
 AND class_memberships.student_user_id = attendance.student_user_id
WHERE attendance.class_id = sqlc.arg('class_id')
  AND attendance.attendance_date = sqlc.arg('attendance_date')
  AND class_memberships.status = 'active'
  AND (
      EXISTS (
          SELECT 1 FROM class_teachers
          WHERE class_teachers.class_id = attendance.class_id
            AND class_teachers.teacher_user_id = sqlc.arg('teacher_user_id')
      )
      OR EXISTS (
          SELECT 1 FROM class_subjects
          WHERE class_subjects.class_id = attendance.class_id
            AND class_subjects.teacher_user_id = sqlc.arg('teacher_user_id')
      )
  )
ORDER BY attendance.student_user_id;

-- name: UpsertTeacherClassAttendanceRecord :exec
INSERT INTO teacher_class_attendance_records (
    class_id, attendance_date, student_user_id, status, marked_by, updated_at
)
VALUES (
    sqlc.arg('class_id'),
    sqlc.arg('attendance_date'),
    sqlc.arg('student_user_id'),
    sqlc.arg('status'),
    sqlc.arg('marked_by'),
    now()
)
ON CONFLICT (class_id, attendance_date, student_user_id) DO UPDATE
SET status = EXCLUDED.status,
    marked_by = EXCLUDED.marked_by,
    updated_at = now();
