-- name: GetStudentConsentState :one
SELECT
    EXISTS (
        SELECT 1
        FROM parent_child_links AS link
        WHERE link.child_user_id = student.id
          AND link.verified_at IS NOT NULL
    ) AS has_verified_guardian,
    consent.id,
    COALESCE(consent.status, 'pending'::consent_status) AS status,
    consent.requested_at,
    consent.expires_at,
    consent.superseded_at
FROM users
    AS student
LEFT JOIN LATERAL (
    SELECT
        id,
        status,
        requested_at,
        expires_at,
        superseded_at
    FROM parental_consents
    WHERE child_user_id = student.id
      AND superseded_at IS NULL
    ORDER BY requested_at DESC, id DESC
    LIMIT 1
) AS consent ON true
WHERE student.id = sqlc.arg('child_user_id');

-- name: GetPublicConsentInvitation :one
SELECT
    consent.id,
    consent.status::text AS status,
    consent.requested_at,
    consent.expires_at,
    consent.superseded_at,
    users.first_name,
    users.last_name
FROM parental_consents AS consent
JOIN users ON users.id = consent.child_user_id
WHERE consent.invite_token_hash = sqlc.arg('invite_token_hash')
  AND consent.superseded_at IS NULL;
