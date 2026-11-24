-- +goose Up

ALTER TABLE classes
    ADD COLUMN annual_hours integer,
    ADD CONSTRAINT classes_annual_hours_check
        CHECK (annual_hours IS NULL OR annual_hours BETWEEN 1 AND 2000);

-- +goose Down

ALTER TABLE classes
    DROP CONSTRAINT IF EXISTS classes_annual_hours_check,
    DROP COLUMN IF EXISTS annual_hours;
