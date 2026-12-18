-- name: TeacherCanManageClass :one
SELECT EXISTS (
    SELECT 1
    FROM class_teachers
    WHERE class_teachers.class_id = sqlc.arg('class_id')
      AND class_teachers.teacher_user_id = sqlc.arg('teacher_user_id')
    UNION ALL
    SELECT 1
    FROM class_subjects
    WHERE class_subjects.class_id = sqlc.arg('class_id')
      AND class_subjects.teacher_user_id = sqlc.arg('teacher_user_id')
) AS allowed;

-- name: CreateTeacherCourse :one
INSERT INTO courses (class_id, created_by, title, status, validated_at)
VALUES (
    sqlc.arg('class_id'),
    sqlc.arg('created_by'),
    sqlc.arg('title'),
    CASE WHEN sqlc.arg('validated')::boolean THEN 'published' ELSE 'draft' END,
    CASE WHEN sqlc.arg('validated')::boolean THEN now() ELSE NULL END
)
RETURNING id, class_id, title, status, validated_at, updated_at;

-- name: UpdateTeacherCourse :one
UPDATE courses
SET class_id = COALESCE(sqlc.narg('class_id'), courses.class_id),
    title = sqlc.arg('title'),
    status = CASE WHEN sqlc.arg('validated')::boolean THEN 'published' ELSE 'draft' END,
    validated_at = CASE
        WHEN sqlc.arg('validated')::boolean THEN COALESCE(validated_at, now())
        ELSE NULL
    END,
    updated_at = now()
WHERE courses.id = sqlc.arg('course_id')
  AND courses.created_by = sqlc.arg('teacher_user_id')
RETURNING id, class_id, title, status, validated_at, updated_at;

-- name: ListTeacherCourses :many
SELECT id, class_id, title, status, validated_at, updated_at
FROM courses
WHERE created_by = sqlc.arg('teacher_user_id')
ORDER BY updated_at DESC, id;

-- name: ListStudentCourses :many
SELECT courses.id, courses.class_id, classes.name AS class_name,
       courses.title, courses.status, courses.updated_at
FROM courses
JOIN classes ON classes.id = courses.class_id
JOIN class_memberships
  ON class_memberships.class_id = courses.class_id
 AND class_memberships.student_user_id = sqlc.arg('student_user_id')
 AND class_memberships.status = 'active'
WHERE courses.status = 'published'
ORDER BY courses.updated_at DESC, courses.id;

-- name: ListStudentSchedule :many
SELECT
    class_subjects.id AS subject_id,
    classes.id AS class_id,
    classes.name AS class_name,
    class_subjects.name AS subject,
    (COALESCE(users.first_name, '') || ' ' || COALESCE(users.last_name, ''))::text AS teacher,
    class_subject_schedule_slots.weekday,
    class_subject_schedule_slots.time_label,
    class_subject_schedule_slots.room
FROM class_memberships
JOIN class_subjects ON class_subjects.class_id = class_memberships.class_id
JOIN classes ON classes.id = class_memberships.class_id
JOIN class_subject_schedule_slots
  ON class_subject_schedule_slots.class_subject_id = class_subjects.id
LEFT JOIN users ON users.id = class_subjects.teacher_user_id
WHERE class_memberships.student_user_id = sqlc.arg('student_user_id')
  AND class_memberships.status = 'active'
ORDER BY class_subject_schedule_slots.weekday,
         class_subject_schedule_slots.time_label,
         class_subjects.sort_order,
         class_subjects.name;

-- name: ReadStudentNotebook :many
WITH student_classes AS (
    SELECT
        classes.id,
        classes.name,
        classes.level,
        classes.school_id,
        class_memberships.status,
        class_memberships.requested_at
    FROM class_memberships
    JOIN classes ON classes.id = class_memberships.class_id
    WHERE class_memberships.student_user_id = sqlc.arg('student_user_id')
      AND class_memberships.status = 'active'
)
SELECT
    student.first_name,
    student.last_name,
    COALESCE(student.phone, '') AS phone,
    COALESCE(student.email, '') AS email,
    COALESCE(to_char(student.birth_date, 'YYYY-MM-DD'), '')::text AS birth_date,
    EXISTS (
        SELECT 1
        FROM class_memberships AS pending_memberships
        WHERE pending_memberships.student_user_id = student.id
          AND pending_memberships.status = 'pending'
    ) AS has_pending_membership,
    student_classes.id AS class_id,
    COALESCE(student_classes.name, '') AS class_name,
    COALESCE(student_classes.level, '') AS class_level,
    COALESCE(schools.name, '') AS school_name,
    COALESCE(student_classes.status::text, '')::text AS membership_status,
    class_subjects.id AS subject_id,
    COALESCE(class_subjects.name, '') AS subject,
    btrim(COALESCE(teachers.first_name, '') || ' ' || COALESCE(teachers.last_name, ''))::text AS teacher,
    syllabus_chapters.id AS chapter_id,
    COALESCE(syllabus_chapters.title, '')::text AS chapter_title,
    syllabus_chapters.weekday,
    syllabus_chapters.scheduled_on,
    syllabus_parts.id AS part_id,
    COALESCE(syllabus_parts.title, '')::text AS part_title,
    syllabus_parts.is_completed AS part_completed,
    syllabus_parts.completed_on AS part_completed_on,
    COALESCE(sac_documents.id::text, '')::text AS course_id,
    COALESCE(sac_documents.title, '')::text AS course_title,
    COALESCE(sac_documents.content, '')::text AS course_content,
    COALESCE(sac_documents.summary, '')::text AS course_summary
FROM users AS student
LEFT JOIN student_classes ON true
LEFT JOIN schools ON schools.id = student_classes.school_id
LEFT JOIN class_subjects ON class_subjects.class_id = student_classes.id
LEFT JOIN users AS teachers ON teachers.id = class_subjects.teacher_user_id
LEFT JOIN syllabus_chapters ON syllabus_chapters.class_subject_id = class_subjects.id
LEFT JOIN syllabus_parts ON syllabus_parts.chapter_id = syllabus_chapters.id
LEFT JOIN syllabus_chapter_documents
    ON syllabus_chapter_documents.chapter_id = syllabus_chapters.id
   AND student_classes.status = 'active'
LEFT JOIN sac_documents
    ON sac_documents.id = syllabus_chapter_documents.document_id
   AND sac_documents.owner_user_id = class_subjects.teacher_user_id
   AND sac_documents.kind = 'cours'
WHERE student.id = sqlc.arg('student_user_id')
ORDER BY student_classes.requested_at DESC NULLS LAST,
         student_classes.id NULLS LAST,
         class_subjects.sort_order NULLS LAST,
         class_subjects.name NULLS LAST,
         syllabus_chapters.sort_order NULLS LAST,
         syllabus_parts.sort_order NULLS LAST,
         syllabus_chapter_documents.sort_order NULLS LAST;

-- name: ListStudentChapterDocuments :many
SELECT
    class_subjects.id AS subject_id,
    syllabus_chapters.id AS chapter_id,
    sac_documents.id AS document_id,
    sac_documents.title,
    files.original_name AS file_name,
    files.mime_type
FROM class_memberships
JOIN class_subjects ON class_subjects.class_id = class_memberships.class_id
JOIN syllabus_chapters ON syllabus_chapters.class_subject_id = class_subjects.id
JOIN syllabus_chapter_documents
    ON syllabus_chapter_documents.chapter_id = syllabus_chapters.id
JOIN sac_documents
    ON sac_documents.id = syllabus_chapter_documents.document_id
   AND sac_documents.owner_user_id = class_subjects.teacher_user_id
JOIN files ON files.id = sac_documents.file_id
WHERE class_memberships.student_user_id = sqlc.arg('student_user_id')
  AND class_memberships.status = 'active'
ORDER BY syllabus_chapters.id,
         syllabus_chapter_documents.sort_order;

-- name: ListTeacherCourseSections :many
SELECT course_sections.id, course_sections.course_id, course_sections.title, course_sections.sort_order
FROM course_sections
JOIN courses ON courses.id = course_sections.course_id
WHERE courses.created_by = sqlc.arg('teacher_user_id')
ORDER BY course_sections.course_id, course_sections.sort_order;

-- name: ListStudentCourseSections :many
SELECT course_sections.id, course_sections.course_id, course_sections.title,
       course_sections.sort_order
FROM course_sections
JOIN courses ON courses.id = course_sections.course_id
JOIN class_memberships
  ON class_memberships.class_id = courses.class_id
 AND class_memberships.student_user_id = sqlc.arg('student_user_id')
 AND class_memberships.status = 'active'
WHERE courses.status = 'published'
ORDER BY course_sections.course_id, course_sections.sort_order;

-- name: ListTeacherCourseBlocks :many
SELECT course_blocks.id, course_blocks.section_id, course_blocks.kind, course_blocks.body, course_blocks.attachment, course_blocks.answer, course_blocks.sort_order
FROM course_blocks
JOIN course_sections ON course_sections.id = course_blocks.section_id
JOIN courses ON courses.id = course_sections.course_id
WHERE courses.created_by = sqlc.arg('teacher_user_id')
ORDER BY course_blocks.section_id, course_blocks.sort_order;

-- name: ListStudentCourseBlocks :many
SELECT course_blocks.id, course_blocks.section_id, course_blocks.kind,
       course_blocks.body, course_blocks.attachment, course_blocks.answer,
       course_blocks.sort_order
FROM course_blocks
JOIN course_sections ON course_sections.id = course_blocks.section_id
JOIN courses ON courses.id = course_sections.course_id
JOIN class_memberships
  ON class_memberships.class_id = courses.class_id
 AND class_memberships.student_user_id = sqlc.arg('student_user_id')
 AND class_memberships.status = 'active'
WHERE courses.status = 'published'
ORDER BY course_blocks.section_id, course_blocks.sort_order;

-- name: DeleteCourseSections :exec
DELETE FROM course_sections
WHERE course_sections.course_id = sqlc.arg('course_id');

-- name: CreateCourseSection :one
INSERT INTO course_sections (course_id, title, sort_order)
VALUES (sqlc.arg('course_id'), sqlc.arg('title'), sqlc.arg('sort_order'))
RETURNING id;

-- name: CreateCourseBlock :exec
INSERT INTO course_blocks (section_id, kind, body, attachment, answer, sort_order)
VALUES (
    sqlc.arg('section_id'),
    sqlc.arg('kind'),
    sqlc.arg('body'),
    sqlc.arg('attachment'),
    sqlc.arg('answer'),
    sqlc.arg('sort_order')
);
