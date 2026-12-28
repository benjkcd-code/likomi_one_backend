-- name: CountStudentUnreadClassAnnouncements :one
SELECT COUNT(DISTINCT news.id)::bigint
FROM news
WHERE COALESCE(news.starts_at, news.created_at) <= now()
  AND (news.expires_at IS NULL OR news.expires_at > now())
  AND EXISTS (
      SELECT 1
      FROM news_targets
      WHERE news_targets.news_id = news.id
        AND (news_targets.role IS NULL OR news_targets.role = 'student')
        AND (
            news_targets.user_id = sqlc.arg('student_user_id')
            OR news_targets.class_id IN (
                SELECT class_memberships.class_id
                FROM class_memberships
                WHERE class_memberships.student_user_id = sqlc.arg('student_user_id')
                  AND class_memberships.status = 'active'
            )
        )
  )
  AND NOT EXISTS (
      SELECT 1
      FROM news_reads
      WHERE news_reads.news_id = news.id
        AND news_reads.user_id = sqlc.arg('student_user_id')
  );

-- name: MarkStudentClassAnnouncementRead :one
WITH eligible AS (
    SELECT news.id AS news_id
    FROM news
    WHERE news.id = sqlc.arg('announcement_id')
      AND COALESCE(news.starts_at, news.created_at) <= now()
      AND (news.expires_at IS NULL OR news.expires_at > now())
      AND EXISTS (
          SELECT 1
          FROM news_targets
          WHERE news_targets.news_id = news.id
            AND (news_targets.role IS NULL OR news_targets.role = 'student')
            AND (
                news_targets.user_id = sqlc.arg('student_user_id')
                OR news_targets.class_id IN (
                    SELECT class_memberships.class_id
                    FROM class_memberships
                    WHERE class_memberships.student_user_id = sqlc.arg('student_user_id')
                      AND class_memberships.status = 'active'
                )
            )
      )
),
inserted AS (
    INSERT INTO news_reads (news_id, user_id)
    SELECT eligible.news_id, sqlc.arg('student_user_id')
    FROM eligible
    ON CONFLICT (news_id, user_id) DO NOTHING
    RETURNING news_id
)
SELECT eligible.news_id
FROM eligible
LEFT JOIN inserted USING (news_id);
