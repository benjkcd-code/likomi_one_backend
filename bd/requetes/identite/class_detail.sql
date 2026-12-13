-- name: GetTeacherClassDetail :one
SELECT
    classes.id,
    classes.name,
    classes.level,
    classes.capacity,
    classes.annual_hours,
    classes.join_code,
    classes.join_code_expires_at,
    COALESCE(schools.name, '') AS school_name,
    (
        SELECT count(*)::bigint
        FROM class_memberships
        JOIN users ON users.id = class_memberships.student_user_id
        WHERE class_memberships.class_id = classes.id
          AND class_memberships.status = 'active'
    ) AS student_count,
    (
        SELECT count(*)::bigint
        FROM class_memberships
        JOIN users ON users.id = class_memberships.student_user_id
        WHERE class_memberships.class_id = classes.id
          AND class_memberships.status = 'active'
          AND users.gender = 'male'
    ) AS male_count,
    (
        SELECT count(*)::bigint
        FROM class_memberships
        JOIN users ON users.id = class_memberships.student_user_id
        WHERE class_memberships.class_id = classes.id
          AND class_memberships.status = 'active'
          AND users.gender = 'female'
    ) AS female_count
FROM classes
LEFT JOIN schools ON schools.id = classes.school_id
WHERE classes.id = sqlc.arg('class_id')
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
  );

-- name: SetTeacherClassAnnualHours :execrows
UPDATE classes
SET annual_hours = sqlc.arg('annual_hours')
WHERE classes.id = sqlc.arg('class_id')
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
  );

-- name: RegenerateTeacherClassJoinCode :one
UPDATE classes
SET join_code = sqlc.arg('join_code'),
    join_code_hash = sqlc.arg('join_code_hash'),
    join_code_expires_at = sqlc.arg('join_code_expires_at')
WHERE classes.id = sqlc.arg('class_id')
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
RETURNING classes.join_code, classes.join_code_expires_at;

-- name: ListClassSubjects :many
SELECT
    class_subjects.id,
    class_subjects.name,
    class_subjects.annual_hours,
    class_subjects.sort_order,
    class_subjects.schedule_configured,
    (COALESCE(users.first_name, '') || ' ' || COALESCE(users.last_name, ''))::text AS teacher_name
FROM class_subjects
LEFT JOIN users ON users.id = class_subjects.teacher_user_id
WHERE class_subjects.class_id = sqlc.arg('class_id')
ORDER BY class_subjects.sort_order, class_subjects.name;

-- name: SetTeacherClassSubjectAnnualHours :execrows
UPDATE class_subjects
SET annual_hours = sqlc.arg('annual_hours')
WHERE class_subjects.id = sqlc.arg('subject_id')
  AND class_subjects.class_id = sqlc.arg('class_id')
  AND (
      EXISTS (
          SELECT 1 FROM class_teachers
          WHERE class_teachers.class_id = class_subjects.class_id
            AND class_teachers.teacher_user_id = sqlc.arg('teacher_user_id')
      )
      OR class_subjects.teacher_user_id = sqlc.arg('teacher_user_id')
  );

-- name: ListClassSyllabusChapters :many
SELECT
    syllabus_chapters.id,
    syllabus_chapters.class_subject_id,
    syllabus_chapters.title,
    syllabus_chapters.first_page,
    syllabus_chapters.last_page,
    syllabus_chapters.page_label,
    syllabus_chapters.note,
    syllabus_chapters.sort_order,
    syllabus_chapters.weekday,
    syllabus_chapters.scheduled_on
FROM syllabus_chapters
JOIN class_subjects ON class_subjects.id = syllabus_chapters.class_subject_id
WHERE class_subjects.class_id = sqlc.arg('class_id')
ORDER BY syllabus_chapters.class_subject_id, syllabus_chapters.sort_order;

-- name: ListClassSyllabusParts :many
SELECT
    syllabus_parts.chapter_id,
    syllabus_parts.title,
    syllabus_parts.is_completed,
    syllabus_parts.completed_on
FROM syllabus_parts
JOIN syllabus_chapters ON syllabus_chapters.id = syllabus_parts.chapter_id
JOIN class_subjects ON class_subjects.id = syllabus_chapters.class_subject_id
WHERE class_subjects.class_id = sqlc.arg('class_id')
ORDER BY syllabus_chapters.class_subject_id,
         syllabus_chapters.sort_order,
         syllabus_parts.sort_order;

-- name: ListClassSubjectScheduleSlots :many
SELECT
    class_subject_schedule_slots.class_subject_id,
    class_subject_schedule_slots.weekday,
    class_subject_schedule_slots.time_label,
    class_subject_schedule_slots.room
FROM class_subject_schedule_slots
JOIN class_subjects ON class_subjects.id = class_subject_schedule_slots.class_subject_id
WHERE class_subjects.class_id = sqlc.arg('class_id')
ORDER BY class_subject_schedule_slots.class_subject_id,
         class_subject_schedule_slots.weekday;

-- name: ListClassSyllabusChapterDocuments :many
SELECT
    syllabus_chapter_documents.chapter_id,
    sac_documents.id AS document_id,
    sac_documents.title,
    sac_documents.kind
FROM syllabus_chapter_documents
JOIN syllabus_chapters ON syllabus_chapters.id = syllabus_chapter_documents.chapter_id
JOIN class_subjects ON class_subjects.id = syllabus_chapters.class_subject_id
JOIN sac_documents ON sac_documents.id = syllabus_chapter_documents.document_id
WHERE class_subjects.class_id = sqlc.arg('class_id')
ORDER BY syllabus_chapter_documents.chapter_id,
         syllabus_chapter_documents.sort_order;

-- name: ListClassLessonsDetail :many
SELECT
    lessons.id,
    lessons.class_subject_id,
    lessons.title,
    lessons.starts_at,
    lessons.ends_at,
    COALESCE(lessons.room, '') AS room,
    COALESCE(syllabus_chapters.title, '') AS chapter_title,
    lessons.status::text AS lesson_status
FROM lessons
JOIN class_subjects ON class_subjects.id = lessons.class_subject_id
LEFT JOIN syllabus_chapters ON syllabus_chapters.id = lessons.chapter_id
WHERE class_subjects.class_id = sqlc.arg('class_id')
  AND lessons.status <> 'cancelled'
ORDER BY lessons.starts_at, lessons.id;
