-- name: ListSacDocuments :many
SELECT
    sac_documents.id,
    sac_documents.class_id,
    sac_documents.title,
    sac_documents.kind,
    sac_documents.content,
    sac_documents.summary,
    sac_documents.file_id,
    COALESCE(files.original_name, '') AS file_name,
    COALESCE(files.mime_type, '') AS file_mime_type,
    COALESCE(files.size_bytes, 0)::bigint AS file_size_bytes,
    COALESCE(classes.name, '') AS class_name,
    sac_documents.synced_at,
    sac_documents.created_at
FROM sac_documents
LEFT JOIN files ON files.id = sac_documents.file_id
LEFT JOIN classes ON classes.id = sac_documents.class_id
WHERE sac_documents.owner_user_id = sqlc.arg('owner_user_id')
ORDER BY sac_documents.created_at DESC, sac_documents.id;

-- name: GetSacDocument :one
SELECT
    sac_documents.id,
    sac_documents.title,
    sac_documents.file_id,
    COALESCE(files.storage_bucket, 'sac') AS storage_bucket,
    COALESCE(files.storage_key, '') AS storage_key,
    COALESCE(files.original_name, '') AS file_name,
    COALESCE(files.mime_type, '') AS file_mime_type
FROM sac_documents
LEFT JOIN files ON files.id = sac_documents.file_id
WHERE sac_documents.id = sqlc.arg('document_id')
  AND sac_documents.owner_user_id = sqlc.arg('owner_user_id');

-- name: GetStudentChapterDocumentFile :one
SELECT files.storage_bucket, files.storage_key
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
  AND syllabus_chapters.id = sqlc.arg('chapter_id')
  AND sac_documents.id = sqlc.arg('document_id');

-- name: ListStudentClassDocuments :many
WITH eligible_documents AS (
    SELECT
        class_sac_documents.document_id,
        class_sac_documents.sort_order
    FROM class_memberships
    JOIN class_subjects
        ON class_subjects.class_id = class_memberships.class_id
    JOIN teacher_class_document_sharing_settings
        ON teacher_class_document_sharing_settings.class_id = class_subjects.class_id
       AND teacher_class_document_sharing_settings.subject_id = class_subjects.id
    JOIN class_sac_documents
        ON class_sac_documents.class_id = class_subjects.class_id
       AND class_sac_documents.teacher_user_id = teacher_class_document_sharing_settings.teacher_user_id
       AND (
           class_sac_documents.class_subject_id IS NULL
           OR class_sac_documents.class_subject_id = class_subjects.id
       )
    JOIN sac_documents
        ON sac_documents.id = class_sac_documents.document_id
       AND sac_documents.owner_user_id = teacher_class_document_sharing_settings.teacher_user_id
    WHERE class_memberships.student_user_id = sqlc.arg('student_user_id')
      AND class_memberships.status = 'active'
      AND class_subjects.id = sqlc.arg('subject_id')
      AND teacher_class_document_sharing_settings.target_students
      AND (
          cardinality(teacher_class_document_sharing_settings.target_student_ids) = 0
          OR class_memberships.student_user_id = ANY(teacher_class_document_sharing_settings.target_student_ids)
      )
      AND (
          teacher_class_document_sharing_settings.duration_hours IS NULL
          OR teacher_class_document_sharing_settings.updated_at
             + make_interval(hours => teacher_class_document_sharing_settings.duration_hours) > now()
      )

    UNION ALL

    SELECT sac_documents.id, 0
    FROM class_memberships
    JOIN class_subjects
        ON class_subjects.class_id = class_memberships.class_id
    JOIN sac_documents
        ON sac_documents.class_id = class_memberships.class_id
       AND (
           EXISTS (
               SELECT 1
               FROM class_teachers
               WHERE class_teachers.class_id = class_memberships.class_id
                 AND class_teachers.teacher_user_id = sac_documents.owner_user_id
           )
           OR EXISTS (
               SELECT 1
               FROM class_subjects AS teacher_subjects
               WHERE teacher_subjects.class_id = class_memberships.class_id
                 AND teacher_subjects.teacher_user_id = sac_documents.owner_user_id
           )
       )
    WHERE class_memberships.student_user_id = sqlc.arg('student_user_id')
      AND class_memberships.status = 'active'
      AND class_subjects.id = sqlc.arg('subject_id')
),
ordered_documents AS (
    SELECT document_id, min(sort_order) AS sort_order
    FROM eligible_documents
    GROUP BY document_id
)
SELECT
    sac_documents.id,
    sac_documents.title,
    sac_documents.content,
    sac_documents.summary,
    COALESCE(files.original_name, '') AS file_name,
    COALESCE(files.mime_type, '') AS file_mime_type,
    COALESCE(files.size_bytes, 0)::bigint AS file_size_bytes
FROM ordered_documents
JOIN sac_documents ON sac_documents.id = ordered_documents.document_id
LEFT JOIN files ON files.id = sac_documents.file_id
ORDER BY ordered_documents.sort_order, sac_documents.title, sac_documents.id;

-- name: GetStudentClassDocumentFile :one
WITH eligible_document AS (
    SELECT sac_documents.id
    FROM class_memberships
    JOIN class_subjects
        ON class_subjects.class_id = class_memberships.class_id
    JOIN teacher_class_document_sharing_settings
        ON teacher_class_document_sharing_settings.class_id = class_subjects.class_id
       AND teacher_class_document_sharing_settings.subject_id = class_subjects.id
    JOIN class_sac_documents
        ON class_sac_documents.class_id = class_subjects.class_id
       AND class_sac_documents.teacher_user_id = teacher_class_document_sharing_settings.teacher_user_id
       AND (
           class_sac_documents.class_subject_id IS NULL
           OR class_sac_documents.class_subject_id = class_subjects.id
       )
    JOIN sac_documents
        ON sac_documents.id = class_sac_documents.document_id
       AND sac_documents.owner_user_id = teacher_class_document_sharing_settings.teacher_user_id
    WHERE class_memberships.student_user_id = sqlc.arg('student_user_id')
      AND class_memberships.status = 'active'
      AND class_subjects.id = sqlc.arg('subject_id')
      AND sac_documents.id = sqlc.arg('document_id')
      AND teacher_class_document_sharing_settings.target_students
      AND (
          cardinality(teacher_class_document_sharing_settings.target_student_ids) = 0
          OR class_memberships.student_user_id = ANY(teacher_class_document_sharing_settings.target_student_ids)
      )
      AND (
          teacher_class_document_sharing_settings.duration_hours IS NULL
          OR teacher_class_document_sharing_settings.updated_at
             + make_interval(hours => teacher_class_document_sharing_settings.duration_hours) > now()
      )

    UNION

    SELECT sac_documents.id
    FROM class_memberships
    JOIN class_subjects
        ON class_subjects.class_id = class_memberships.class_id
    JOIN sac_documents
        ON sac_documents.class_id = class_memberships.class_id
       AND sac_documents.id = sqlc.arg('document_id')
       AND (
           EXISTS (
               SELECT 1
               FROM class_teachers
               WHERE class_teachers.class_id = class_memberships.class_id
                 AND class_teachers.teacher_user_id = sac_documents.owner_user_id
           )
           OR EXISTS (
               SELECT 1
               FROM class_subjects AS teacher_subjects
               WHERE teacher_subjects.class_id = class_memberships.class_id
                 AND teacher_subjects.teacher_user_id = sac_documents.owner_user_id
           )
       )
    WHERE class_memberships.student_user_id = sqlc.arg('student_user_id')
      AND class_memberships.status = 'active'
      AND class_subjects.id = sqlc.arg('subject_id')
)
SELECT files.storage_bucket, files.storage_key
FROM eligible_document
JOIN sac_documents ON sac_documents.id = eligible_document.id
JOIN files ON files.id = sac_documents.file_id;

-- name: CreateSacFile :one
INSERT INTO files (owner_user_id, storage_bucket, storage_key, original_name, mime_type, size_bytes)
VALUES (
    sqlc.arg('owner_user_id'),
    sqlc.arg('storage_bucket'),
    sqlc.arg('storage_key'),
    sqlc.arg('original_name'),
    sqlc.arg('mime_type'),
    sqlc.arg('size_bytes')
)
RETURNING id;

-- name: CreateSacDocument :one
INSERT INTO sac_documents (
    owner_user_id,
    class_id,
    title,
    kind,
    content,
    summary,
    file_id,
    synced_at
)
VALUES (
    sqlc.arg('owner_user_id'),
    sqlc.arg('class_id'),
    sqlc.arg('title'),
    sqlc.arg('kind'),
    sqlc.arg('content'),
    sqlc.arg('summary'),
    sqlc.arg('file_id'),
    sqlc.arg('synced_at')
)
RETURNING id, created_at;

-- name: UpdateSacDocumentText :execrows
UPDATE sac_documents
SET content = sqlc.arg('content'),
    summary = sqlc.arg('summary'),
    updated_at = now()
WHERE sac_documents.id = sqlc.arg('document_id')
  AND sac_documents.owner_user_id = sqlc.arg('owner_user_id');

-- name: DeleteSacDocument :execrows
DELETE FROM sac_documents
WHERE sac_documents.id = sqlc.arg('document_id')
  AND sac_documents.owner_user_id = sqlc.arg('owner_user_id');

-- name: DeleteSacFile :exec
DELETE FROM files WHERE files.id = sqlc.arg('file_id');

-- name: MarkSacDocumentsSynced :execrows
UPDATE sac_documents
SET synced_at = now(),
    updated_at = now()
WHERE sac_documents.owner_user_id = sqlc.arg('owner_user_id')
  AND sac_documents.synced_at IS NULL;

-- name: ListSacPlaylists :many
SELECT sac_playlists.id, sac_playlists.name
FROM sac_playlists
WHERE sac_playlists.owner_user_id = sqlc.arg('owner_user_id')
ORDER BY sac_playlists.name, sac_playlists.id;

-- name: ListSacPlaylistDocuments :many
SELECT sac_playlist_documents.playlist_id, sac_playlist_documents.document_id, sac_playlist_documents.sort_order
FROM sac_playlist_documents
JOIN sac_playlists ON sac_playlists.id = sac_playlist_documents.playlist_id
WHERE sac_playlists.owner_user_id = sqlc.arg('owner_user_id')
ORDER BY sac_playlist_documents.playlist_id, sac_playlist_documents.sort_order;

-- name: SacPlaylistOwned :one
SELECT EXISTS (
    SELECT 1
    FROM sac_playlists
    WHERE sac_playlists.id = sqlc.arg('playlist_id')
      AND sac_playlists.owner_user_id = sqlc.arg('owner_user_id')
) AS owned;

-- name: CreateSacPlaylist :one
INSERT INTO sac_playlists (owner_user_id, name)
VALUES (sqlc.arg('owner_user_id'), sqlc.arg('name'))
RETURNING id, name;

-- name: RenameSacPlaylist :execrows
UPDATE sac_playlists
SET name = sqlc.arg('name'),
    updated_at = now()
WHERE sac_playlists.id = sqlc.arg('playlist_id')
  AND sac_playlists.owner_user_id = sqlc.arg('owner_user_id');

-- name: DeleteSacPlaylist :execrows
DELETE FROM sac_playlists
WHERE sac_playlists.id = sqlc.arg('playlist_id')
  AND sac_playlists.owner_user_id = sqlc.arg('owner_user_id');

-- name: DeleteSacPlaylistDocuments :exec
DELETE FROM sac_playlist_documents
WHERE sac_playlist_documents.playlist_id = sqlc.arg('playlist_id');

-- name: AddSacPlaylistDocument :exec
INSERT INTO sac_playlist_documents (playlist_id, document_id, sort_order)
SELECT
    sqlc.arg('playlist_id'),
    sac_documents.id,
    sqlc.arg('sort_order')
FROM sac_documents
WHERE sac_documents.id = sqlc.arg('document_id')
  AND sac_documents.owner_user_id = sqlc.arg('owner_user_id')
ON CONFLICT (playlist_id, document_id) DO NOTHING;
