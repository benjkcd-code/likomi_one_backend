-- +goose Up

ALTER TABLE parental_consents
    ALTER COLUMN parent_contact DROP NOT NULL,
    ADD COLUMN superseded_at timestamptz;

ALTER TABLE parent_child_links
    ADD COLUMN verified_at timestamptz,
    ADD COLUMN verification_method text,
    ADD CONSTRAINT parent_child_links_verification_check CHECK (
        (verified_at IS NULL AND verification_method IS NULL)
        OR (
            verified_at IS NOT NULL
            AND verification_method IS NOT NULL
            AND char_length(btrim(verification_method)) BETWEEN 1 AND 100
        )
    );

UPDATE parental_consents
SET superseded_at = COALESCE(expires_at, requested_at, now())
WHERE status = 'pending'
  AND superseded_at IS NULL;

CREATE INDEX parent_child_links_child_verified_idx
    ON parent_child_links (child_user_id, parent_user_id)
    WHERE verified_at IS NOT NULL;

CREATE INDEX parental_consents_child_current_idx
    ON parental_consents (child_user_id, requested_at DESC)
    WHERE superseded_at IS NULL;

CREATE TABLE parental_consent_decisions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    consent_id uuid NOT NULL UNIQUE REFERENCES parental_consents(id) ON DELETE CASCADE,
    parent_user_id uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    decision text NOT NULL CHECK (decision IN ('accepted', 'refused')),
    decided_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down

DROP TABLE IF EXISTS parental_consent_decisions;
DROP INDEX IF EXISTS parental_consents_child_current_idx;
DROP INDEX IF EXISTS parent_child_links_child_verified_idx;
ALTER TABLE parent_child_links
    DROP CONSTRAINT IF EXISTS parent_child_links_verification_check,
    DROP COLUMN IF EXISTS verification_method,
    DROP COLUMN IF EXISTS verified_at;
ALTER TABLE parental_consents
    DROP COLUMN IF EXISTS superseded_at,
    ALTER COLUMN parent_contact SET NOT NULL;
