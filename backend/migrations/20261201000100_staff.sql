-- +goose Up
CREATE TABLE staff_employees (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    hr_code text NOT NULL,
    full_name text NOT NULL,
    short_name text NOT NULL,
    kind text NOT NULL,
    active boolean NOT NULL DEFAULT true,
    user_id uuid,
    joined_on date,
    left_on date,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT staff_employees_hr_code_key UNIQUE (hr_code),
    CONSTRAINT staff_employees_kind_check CHECK (kind IN ('shift', 'office')),
    CONSTRAINT staff_employees_dates_check CHECK (joined_on IS NULL OR left_on IS NULL OR left_on >= joined_on)
);

CREATE UNIQUE INDEX staff_employees_short_name_lower_key ON staff_employees (lower(short_name));

-- +goose Down
DROP TABLE staff_employees;
