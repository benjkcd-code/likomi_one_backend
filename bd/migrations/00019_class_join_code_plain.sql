-- +goose Up

-- Le code de classe est désormais conservé en clair pour pouvoir être réaffiché
-- au professeur. L'empreinte SHA-256 (join_code_hash) reste seule utilisée pour
-- vérifier un code saisi par un élève.
ALTER TABLE classes
    ADD COLUMN join_code text;

ALTER TABLE classes
    ADD CONSTRAINT classes_join_code_format_check
    CHECK (join_code IS NULL OR join_code ~ '^[A-Z0-9]{4}-[A-Z0-9]{4}$');

-- +goose Down

ALTER TABLE classes DROP CONSTRAINT IF EXISTS classes_join_code_format_check;
ALTER TABLE classes DROP COLUMN IF EXISTS join_code;
