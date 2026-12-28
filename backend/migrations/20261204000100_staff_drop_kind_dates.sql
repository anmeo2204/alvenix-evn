-- +goose Up
ALTER TABLE staff_employees
    DROP CONSTRAINT staff_employees_dates_check,
    DROP CONSTRAINT staff_employees_kind_check,
    DROP COLUMN kind,
    DROP COLUMN joined_on,
    DROP COLUMN left_on;

-- +goose Down
ALTER TABLE staff_employees
    ADD COLUMN kind text NOT NULL DEFAULT 'shift',
    ADD COLUMN joined_on date,
    ADD COLUMN left_on date,
    ADD CONSTRAINT staff_employees_kind_check CHECK (kind IN ('shift', 'office')),
    ADD CONSTRAINT staff_employees_dates_check CHECK (joined_on IS NULL OR left_on IS NULL OR left_on >= joined_on);
ALTER TABLE staff_employees ALTER COLUMN kind DROP DEFAULT;
