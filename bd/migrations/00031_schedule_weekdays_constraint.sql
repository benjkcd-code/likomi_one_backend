-- +goose Up

ALTER TABLE class_subject_schedule_slots
    DROP CONSTRAINT IF EXISTS class_subject_schedule_slots_weekday_check;

ALTER TABLE class_subject_schedule_slots
    ADD CONSTRAINT class_subject_schedule_slots_weekday_check
    CHECK (weekday BETWEEN 1 AND 7);

-- +goose Down

ALTER TABLE class_subject_schedule_slots
    DROP CONSTRAINT IF EXISTS class_subject_schedule_slots_weekday_check;

ALTER TABLE class_subject_schedule_slots
    ADD CONSTRAINT class_subject_schedule_slots_weekday_check
    CHECK (weekday BETWEEN 1 AND 5);
