-- +goose Up
CREATE TABLE calendar_holidays (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), day date NOT NULL UNIQUE,
 label text NOT NULL CHECK (length(btrim(label)) > 0), lunar_label text,
 is_company_off boolean NOT NULL DEFAULT true, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE calendar_months (
 year integer NOT NULL, month integer NOT NULL CHECK (month BETWEEN 1 AND 12), norm_days integer NOT NULL CHECK (norm_days >= 0),
 status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','published','locked')),
 published_by uuid, published_at timestamptz, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(year,month)
);
-- +goose Down
DROP TABLE IF EXISTS calendar_months;
DROP TABLE IF EXISTS calendar_holidays;
