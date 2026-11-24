-- name: CreateCourseSourceFile :one
INSERT INTO files (owner_user_id, storage_key, original_name, mime_type, size_bytes)
VALUES (
    sqlc.arg('owner_user_id'),
    sqlc.arg('storage_key'),
    sqlc.arg('original_name'),
    sqlc.arg('mime_type'),
    sqlc.arg('size_bytes')
)
RETURNING id;

-- name: CreateCourseSource :one
INSERT INTO course_sources (
    owner_user_id,
    course_id,
    file_id,
    source_type,
    status
)
VALUES (
    sqlc.arg('owner_user_id'),
    sqlc.narg('course_id'),
    sqlc.arg('file_id'),
    sqlc.arg('source_type'),
    'processing'
)
RETURNING id, created_at;

-- name: CourseOwnedByTeacher :one
SELECT EXISTS (
    SELECT 1
    FROM courses
    WHERE courses.id = sqlc.arg('course_id')
      AND courses.created_by = sqlc.arg('teacher_user_id')
) AS owned;

-- name: ListCourseSources :many
SELECT
    course_sources.id,
    course_sources.course_id,
    course_sources.source_type,
    course_sources.status,
    course_sources.page_count,
    course_sources.ocr_text,
    course_sources.ocr_pages,
    course_sources.ocr_model,
    course_sources.failure_code,
    course_sources.validated_at,
    course_sources.sort_order,
    course_sources.created_at,
    files.original_name,
    files.mime_type,
    files.size_bytes
FROM course_sources
JOIN files ON files.id = course_sources.file_id
WHERE course_sources.owner_user_id = sqlc.arg('owner_user_id')
  AND (
      sqlc.narg('course_id')::uuid IS NULL
      OR course_sources.course_id = sqlc.narg('course_id')
  )
ORDER BY course_sources.created_at DESC, course_sources.id;

-- name: GetCourseSource :one
SELECT
    course_sources.id,
    course_sources.course_id,
    course_sources.source_type,
    course_sources.status,
    course_sources.page_count,
    course_sources.ocr_text,
    course_sources.ocr_pages,
    course_sources.ocr_model,
    course_sources.failure_code,
    course_sources.validated_at,
    course_sources.sort_order,
    course_sources.created_at,
    files.original_name,
    files.mime_type,
    files.size_bytes
FROM course_sources
JOIN files ON files.id = course_sources.file_id
WHERE course_sources.id = sqlc.arg('source_id')
  AND course_sources.owner_user_id = sqlc.arg('owner_user_id');

-- name: GetCourseSourceFile :one
SELECT
    files.storage_key,
    files.mime_type,
    files.original_name
FROM course_sources
JOIN files ON files.id = course_sources.file_id
WHERE course_sources.id = sqlc.arg('source_id')
  AND course_sources.owner_user_id = sqlc.arg('owner_user_id');

-- name: UpdateCourseSourceExtraction :execrows
UPDATE course_sources
SET status = 'ready',
    page_count = sqlc.arg('page_count'),
    ocr_text = sqlc.arg('ocr_text'),
    ocr_pages = sqlc.arg('ocr_pages'),
    ocr_model = sqlc.arg('ocr_model'),
    failure_code = '',
    updated_at = now()
WHERE course_sources.id = sqlc.arg('source_id')
  AND course_sources.owner_user_id = sqlc.arg('owner_user_id');

-- name: FailCourseSource :execrows
UPDATE course_sources
SET status = 'failed',
    failure_code = sqlc.arg('failure_code'),
    updated_at = now()
WHERE course_sources.id = sqlc.arg('source_id')
  AND course_sources.owner_user_id = sqlc.arg('owner_user_id');

-- name: UpdateCourseSourceText :execrows
UPDATE course_sources
SET ocr_text = sqlc.arg('ocr_text'),
    ocr_pages = sqlc.arg('ocr_pages'),
    updated_at = now()
WHERE course_sources.id = sqlc.arg('source_id')
  AND course_sources.owner_user_id = sqlc.arg('owner_user_id');

-- name: ValidateCourseSource :execrows
UPDATE course_sources
SET validated_at = now(),
    updated_at = now()
WHERE course_sources.id = sqlc.arg('source_id')
  AND course_sources.owner_user_id = sqlc.arg('owner_user_id')
  AND course_sources.status = 'ready';

-- name: DeleteCourseSource :one
DELETE FROM course_sources
WHERE course_sources.id = sqlc.arg('source_id')
  AND course_sources.owner_user_id = sqlc.arg('owner_user_id')
RETURNING file_id;

-- name: DeleteFileByID :one
DELETE FROM files
WHERE files.id = sqlc.arg('file_id')
RETURNING storage_key;

-- name: ListTeacherCourseSources :many
SELECT course_sources.course_id, course_sources.id
FROM course_sources
JOIN courses ON courses.id = course_sources.course_id
WHERE courses.created_by = sqlc.arg('teacher_user_id')
ORDER BY course_sources.course_id, course_sources.sort_order, course_sources.id;

-- name: DetachCourseSources :exec
UPDATE course_sources
SET course_id = NULL,
    sort_order = 0,
    updated_at = now()
WHERE course_sources.course_id = sqlc.arg('course_id')
  AND course_sources.owner_user_id = sqlc.arg('owner_user_id');

-- name: AttachCourseSource :execrows
UPDATE course_sources
SET course_id = sqlc.arg('course_id'),
    sort_order = sqlc.arg('sort_order'),
    updated_at = now()
WHERE course_sources.id = sqlc.arg('source_id')
  AND course_sources.owner_user_id = sqlc.arg('owner_user_id')
  AND course_sources.validated_at IS NOT NULL;

-- name: AssociateCourseSource :execrows
UPDATE course_sources
SET course_id = sqlc.narg('course_id'),
    sort_order = CASE
        WHEN sqlc.narg('course_id')::uuid IS NULL THEN 0
        ELSE (
            SELECT COALESCE(MAX(existing.sort_order) + 1, 0)
            FROM course_sources AS existing
            WHERE existing.course_id = sqlc.narg('course_id')
              AND existing.id <> course_sources.id
        )
    END,
    updated_at = now()
WHERE course_sources.id = sqlc.arg('source_id')
  AND course_sources.owner_user_id = sqlc.arg('owner_user_id');
