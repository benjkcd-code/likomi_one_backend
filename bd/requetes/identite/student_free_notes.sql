-- name: ListStudentFreeNotes :many
SELECT
    student_free_notes.id,
    student_free_notes.content,
    student_free_notes.class_subject_id,
    COALESCE(class_subjects.name, '')::text AS subject,
    student_free_notes.chapter_id,
    COALESCE(syllabus_chapters.title, '')::text AS chapter_title,
    student_free_notes.lesson_id,
    COALESCE(lessons.title, '')::text AS lesson_title,
    student_free_notes.bold_ranges::text AS bold_ranges,
    student_free_notes.created_at,
    student_free_notes.updated_at
FROM student_free_notes
LEFT JOIN class_subjects
  ON class_subjects.id = student_free_notes.class_subject_id
LEFT JOIN syllabus_chapters
  ON syllabus_chapters.id = student_free_notes.chapter_id
LEFT JOIN lessons
  ON lessons.id = student_free_notes.lesson_id
WHERE student_free_notes.student_user_id = sqlc.arg('student_user_id')
ORDER BY student_free_notes.created_at DESC, student_free_notes.id;

-- name: GetStudentFreeNote :one
SELECT
    student_free_notes.id,
    student_free_notes.content,
    student_free_notes.class_subject_id,
    COALESCE(class_subjects.name, '')::text AS subject,
    student_free_notes.chapter_id,
    COALESCE(syllabus_chapters.title, '')::text AS chapter_title,
    student_free_notes.lesson_id,
    COALESCE(lessons.title, '')::text AS lesson_title,
    student_free_notes.bold_ranges::text AS bold_ranges,
    student_free_notes.created_at,
    student_free_notes.updated_at
FROM student_free_notes
LEFT JOIN class_subjects
  ON class_subjects.id = student_free_notes.class_subject_id
LEFT JOIN syllabus_chapters
  ON syllabus_chapters.id = student_free_notes.chapter_id
LEFT JOIN lessons
  ON lessons.id = student_free_notes.lesson_id
WHERE student_free_notes.id = sqlc.arg('id')
  AND student_free_notes.student_user_id = sqlc.arg('student_user_id');

-- name: CreateStudentFreeNote :one
INSERT INTO student_free_notes (
    student_user_id,
    content,
    class_subject_id,
    chapter_id,
    lesson_id,
    bold_ranges
)
VALUES (
    sqlc.arg('student_user_id'),
    sqlc.arg('content'),
    sqlc.narg('class_subject_id'),
    sqlc.narg('chapter_id'),
    sqlc.narg('lesson_id'),
    sqlc.arg('bold_ranges')::jsonb
)
RETURNING id;

-- name: UpdateStudentFreeNote :one
UPDATE student_free_notes
SET content = sqlc.arg('content'),
    class_subject_id = sqlc.narg('class_subject_id'),
    chapter_id = sqlc.narg('chapter_id'),
    lesson_id = sqlc.narg('lesson_id'),
    bold_ranges = sqlc.arg('bold_ranges')::jsonb,
    updated_at = now()
WHERE id = sqlc.arg('id')
  AND student_user_id = sqlc.arg('student_user_id')
RETURNING id;

-- name: DeleteStudentFreeNote :execrows
DELETE FROM student_free_notes
WHERE id = sqlc.arg('id')
  AND student_user_id = sqlc.arg('student_user_id');

-- name: StudentCanUseFreeNoteTargets :one
SELECT EXISTS (
    SELECT 1
    FROM class_subjects
    JOIN class_memberships
      ON class_memberships.class_id = class_subjects.class_id
     AND class_memberships.student_user_id = sqlc.arg('student_user_id')
     AND class_memberships.status = 'active'
    WHERE class_subjects.id = sqlc.arg('class_subject_id')
      AND (
          sqlc.narg('chapter_id')::uuid IS NULL
          OR EXISTS (
              SELECT 1
              FROM syllabus_chapters
              WHERE syllabus_chapters.id = sqlc.narg('chapter_id')
                AND syllabus_chapters.class_subject_id = class_subjects.id
          )
      )
      AND (
          sqlc.narg('lesson_id')::uuid IS NULL
          OR EXISTS (
              SELECT 1
              FROM lessons
              WHERE lessons.id = sqlc.narg('lesson_id')
                AND lessons.class_subject_id = class_subjects.id
          )
      )
      AND (
          sqlc.narg('chapter_id')::uuid IS NULL
          OR sqlc.narg('lesson_id')::uuid IS NULL
          OR EXISTS (
              SELECT 1
              FROM lessons
              WHERE lessons.id = sqlc.narg('lesson_id')
                AND lessons.chapter_id = sqlc.narg('chapter_id')
          )
      )
) AS allowed;
