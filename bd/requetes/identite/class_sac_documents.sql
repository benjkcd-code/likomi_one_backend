-- name: ListTeacherClassSacDocumentIDs :many
SELECT document_id
FROM class_sac_documents
WHERE class_id = sqlc.arg('class_id')
  AND teacher_user_id = sqlc.arg('teacher_user_id')
ORDER BY sort_order, document_id;
