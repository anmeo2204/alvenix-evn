-- +goose Up
ALTER TABLE roster_swaps ADD COLUMN from_employee_id uuid NOT NULL;
ALTER TABLE roster_swaps ADD COLUMN work_date date NOT NULL;
ALTER TABLE roster_swaps ADD COLUMN shift_code text NOT NULL REFERENCES roster_shift_types(code);
-- +goose Down
ALTER TABLE roster_swaps DROP COLUMN shift_code;
ALTER TABLE roster_swaps DROP COLUMN work_date;
ALTER TABLE roster_swaps DROP COLUMN from_employee_id;
