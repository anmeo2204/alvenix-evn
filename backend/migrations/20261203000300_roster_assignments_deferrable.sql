-- +goose Up
ALTER TABLE roster_assignments DROP CONSTRAINT roster_assignments_work_date_employee_id_key;
ALTER TABLE roster_assignments ADD CONSTRAINT roster_assignments_work_date_employee_id_key UNIQUE (work_date,employee_id) DEFERRABLE INITIALLY IMMEDIATE;
-- +goose Down
ALTER TABLE roster_assignments DROP CONSTRAINT roster_assignments_work_date_employee_id_key;
ALTER TABLE roster_assignments ADD CONSTRAINT roster_assignments_work_date_employee_id_key UNIQUE (work_date,employee_id);
