-- +goose Up
CREATE TABLE roster_shift_types (
    code text PRIMARY KEY,
    name text NOT NULL,
    start_time time,
    end_time time,
    comp_hours numeric NOT NULL,
    counts_as_shift boolean NOT NULL,
    CONSTRAINT roster_shift_types_code_check CHECK (code IN ('HC','C11','C22','C33'))
);
INSERT INTO roster_shift_types (code,name,start_time,end_time,comp_hours,counts_as_shift) VALUES
('HC','Hành chính',NULL,NULL,0,false),
('C11','Ca I','06:00','14:00',0.75,true),
('C22','Ca II','14:00','22:00',0.5,true),
('C33','Ca III','22:00','06:00',0.5,true);
CREATE TABLE roster_assignments (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(), work_date date NOT NULL, employee_id uuid NOT NULL,
    shift_code text NOT NULL REFERENCES roster_shift_types(code), created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT roster_assignments_work_date_employee_id_key UNIQUE (work_date,employee_id)
);
CREATE UNIQUE INDEX roster_assignments_work_date_shift_code_key ON roster_assignments(work_date,shift_code) WHERE shift_code IN ('C11','C22','C33');
CREATE TABLE roster_off_days (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(), employee_id uuid NOT NULL, work_date date NOT NULL,
    kind text NOT NULL, note text NOT NULL DEFAULT '',
    CONSTRAINT roster_off_days_kind_check CHECK (kind IN ('leave','comp','holiday','other')),
    CONSTRAINT roster_off_days_employee_id_work_date_key UNIQUE (employee_id,work_date)
);
CREATE TABLE roster_swaps (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(), assignment_id uuid NOT NULL REFERENCES roster_assignments(id),
    to_employee_id uuid NOT NULL, reason text NOT NULL, status text NOT NULL DEFAULT 'pending', requested_by uuid NOT NULL,
    decided_by uuid, decided_at timestamptz, created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT roster_swaps_status_check CHECK (status IN ('pending','approved','rejected','cancelled'))
);
CREATE TABLE roster_rules (key text PRIMARY KEY, value numeric NOT NULL);
INSERT INTO roster_rules (key,value) VALUES ('max_consecutive_shift_days',3);

-- +goose Down
DROP TABLE roster_rules;
DROP TABLE roster_swaps;
DROP TABLE roster_off_days;
DROP TABLE roster_assignments;
DROP TABLE roster_shift_types;
