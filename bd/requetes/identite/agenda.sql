-- name: TeacherCanManageAgendaSubject :one
SELECT EXISTS (
    SELECT 1
    FROM class_subjects
    WHERE class_subjects.id = sqlc.arg('class_subject_id')
      AND class_subjects.class_id = sqlc.arg('class_id')
      AND (
          class_subjects.teacher_user_id = sqlc.arg('teacher_user_id')
          OR EXISTS (
              SELECT 1
              FROM class_teachers
              WHERE class_teachers.class_id = class_subjects.class_id
                AND class_teachers.teacher_user_id = sqlc.arg('teacher_user_id')
          )
      )
) AS allowed;

-- name: TeacherCanManageAgendaClass :one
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

-- name: CreateTeacherHomework :one
INSERT INTO homework (
    class_subject_id, lesson_id, exercise_id, created_by, title,
    instructions, due_at, platform
)
VALUES (
    sqlc.arg('class_subject_id'),
    sqlc.narg('lesson_id'),
    sqlc.narg('exercise_id'),
    sqlc.arg('created_by'),
    sqlc.arg('title'),
    sqlc.narg('instructions'),
    sqlc.arg('due_at'),
    sqlc.narg('platform')
)
RETURNING id, class_subject_id, lesson_id, exercise_id, title,
          instructions, assigned_at, due_at, platform;

-- name: CreateTeacherAssessment :one
INSERT INTO assessments (
    class_subject_id, created_by, title, summary, scheduled_at, material, announced
)
VALUES (
    sqlc.arg('class_subject_id'),
    sqlc.arg('created_by'),
    sqlc.arg('title'),
    sqlc.narg('summary'),
    sqlc.arg('scheduled_at'),
    sqlc.narg('material'),
    sqlc.arg('announced')
)
RETURNING id, class_subject_id, title, summary, scheduled_at, material, announced;

-- name: CreateAssessmentTopic :exec
INSERT INTO assessment_topics (assessment_id, title, detail, chapter_id, sort_order)
VALUES (
    sqlc.arg('assessment_id'),
    sqlc.arg('title'),
    sqlc.narg('detail'),
    sqlc.narg('chapter_id'),
    sqlc.arg('sort_order')
);

-- name: CreateTeacherNews :one
INSERT INTO news (
    author_user_id, class_subject_id, kind, title, body, urgent, updates_notebook, starts_at, expires_at
)
VALUES (
    sqlc.arg('author_user_id'),
    sqlc.arg('class_subject_id'),
    sqlc.arg('kind'),
    sqlc.arg('title'),
    sqlc.arg('body'),
    sqlc.arg('urgent'),
    sqlc.arg('updates_notebook'),
    sqlc.narg('starts_at'),
    COALESCE(sqlc.narg('starts_at'), now())
        + make_interval(hours => sqlc.arg('duration_hours')::integer)
)
RETURNING id, kind, title, body, urgent, starts_at, created_at;

-- name: CreateTeacherNewsClassTarget :exec
INSERT INTO news_targets (news_id, class_id, role)
VALUES (sqlc.arg('news_id'), sqlc.arg('class_id'), sqlc.arg('role')::account_role);

-- name: ListStudentAgendaHomework :many
SELECT
    homework.id,
    class_subjects.class_id,
    class_subjects.name AS subject,
    homework.title,
    COALESCE(homework.instructions, '')::text AS instructions,
    homework.assigned_at,
    homework.due_at,
    homework.exercise_id,
    homework.lesson_id,
    homework.platform,
    COALESCE(homework_status.is_done, false)::boolean AS done
FROM class_memberships
JOIN class_subjects ON class_subjects.class_id = class_memberships.class_id
JOIN homework ON homework.class_subject_id = class_subjects.id
LEFT JOIN homework_status
  ON homework_status.homework_id = homework.id
 AND homework_status.student_user_id = class_memberships.student_user_id
WHERE class_memberships.student_user_id = sqlc.arg('student_user_id')
  AND class_memberships.status = 'active'
  AND homework.due_at >= sqlc.arg('from_date')
  AND homework.due_at < sqlc.arg('to_date')
ORDER BY homework.due_at, homework.id;

-- name: SetStudentHomeworkStatus :one
INSERT INTO homework_status (homework_id, student_user_id, is_done, done_at)
SELECT
    homework.id,
    class_memberships.student_user_id,
    sqlc.arg('is_done')::boolean,
    CASE WHEN sqlc.arg('is_done')::boolean THEN now() ELSE NULL END
FROM homework
JOIN class_subjects ON class_subjects.id = homework.class_subject_id
JOIN class_memberships
  ON class_memberships.class_id = class_subjects.class_id
 AND class_memberships.student_user_id = sqlc.arg('student_user_id')
 AND class_memberships.status = 'active'
WHERE homework.id = sqlc.arg('homework_id')
ON CONFLICT (homework_id, student_user_id)
DO UPDATE SET
    is_done = EXCLUDED.is_done,
    done_at = EXCLUDED.done_at,
    updated_at = now()
RETURNING homework_id;

-- name: ListStudentAgendaAssessments :many
SELECT
    assessments.id,
    class_subjects.class_id,
    class_subjects.name AS subject,
    assessments.title,
    COALESCE(assessments.summary, '')::text AS summary,
    assessments.scheduled_at,
    COALESCE(assessments.material, '')::text AS material,
    assessments.created_at
FROM class_memberships
JOIN class_subjects ON class_subjects.class_id = class_memberships.class_id
JOIN assessments ON assessments.class_subject_id = class_subjects.id
WHERE class_memberships.student_user_id = sqlc.arg('student_user_id')
  AND class_memberships.status = 'active'
  AND assessments.announced = true
  AND assessments.scheduled_at >= sqlc.arg('from_date')
  AND assessments.scheduled_at < sqlc.arg('to_date')
ORDER BY assessments.scheduled_at, assessments.id;

-- name: ListStudentAgendaAssessmentTopics :many
SELECT
    assessment_topics.assessment_id,
    assessment_topics.title,
    COALESCE(assessment_topics.detail, '')::text AS detail,
    assessment_topics.chapter_id
FROM class_memberships
JOIN class_subjects ON class_subjects.class_id = class_memberships.class_id
JOIN assessments ON assessments.class_subject_id = class_subjects.id
JOIN assessment_topics ON assessment_topics.assessment_id = assessments.id
WHERE class_memberships.student_user_id = sqlc.arg('student_user_id')
  AND class_memberships.status = 'active'
  AND assessments.announced = true
  AND assessments.scheduled_at >= sqlc.arg('from_date')
  AND assessments.scheduled_at < sqlc.arg('to_date')
ORDER BY assessment_topics.assessment_id, assessment_topics.sort_order;

-- name: ListStudentAgendaNews :many
SELECT DISTINCT
    news.id,
    ARRAY(
        SELECT DISTINCT class_targets.class_id
        FROM news_targets AS class_targets
        WHERE class_targets.news_id = news.id
          AND class_targets.class_id IN (
              SELECT class_memberships.class_id
              FROM class_memberships
              WHERE class_memberships.student_user_id = sqlc.arg('student_user_id')
                AND class_memberships.status = 'active'
          )
          AND (class_targets.role IS NULL OR class_targets.role = 'student')
        ORDER BY class_targets.class_id
    )::uuid[] AS class_ids,
    news.kind,
    news.title,
    news.body,
    news.urgent,
    COALESCE(class_subjects.name, '')::text AS subject,
    COALESCE(
        NULLIF(
            BTRIM(COALESCE(users.first_name, '') || ' ' || COALESCE(users.last_name, '')),
            ''
        ),
        ''
    )::text AS teacher_name,
    COALESCE(news.starts_at, news.created_at) AS starts_at,
    news.created_at,
    news.expires_at
FROM news
JOIN news_targets ON news_targets.news_id = news.id
LEFT JOIN class_subjects ON class_subjects.id = news.class_subject_id
LEFT JOIN users ON users.id = news.author_user_id
WHERE (
    news_targets.user_id = sqlc.arg('student_user_id')
    OR news_targets.class_id IN (
        SELECT class_memberships.class_id
        FROM class_memberships
        WHERE class_memberships.student_user_id = sqlc.arg('student_user_id')
          AND class_memberships.status = 'active'
    )
)
AND (news_targets.role IS NULL OR news_targets.role = 'student')
AND COALESCE(news.starts_at, news.created_at) < sqlc.arg('to_date')
AND (news.expires_at IS NULL OR news.expires_at > sqlc.arg('from_date'))
ORDER BY starts_at, news.id;
