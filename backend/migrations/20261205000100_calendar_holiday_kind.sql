-- +goose Up
-- kind replaces is_company_off: 'off' (holiday or substitute day off), 'makeup' (a weekend that is worked), 'note' (listed only).
ALTER TABLE calendar_holidays ADD COLUMN kind text NOT NULL DEFAULT 'off'
    CONSTRAINT calendar_holidays_kind_check CHECK (kind IN ('off', 'makeup', 'note'));
UPDATE calendar_holidays SET kind = 'note' WHERE NOT is_company_off;
ALTER TABLE calendar_holidays DROP COLUMN is_company_off;

-- +goose Down
ALTER TABLE calendar_holidays ADD COLUMN is_company_off boolean NOT NULL DEFAULT true;
UPDATE calendar_holidays SET is_company_off = (kind = 'off');
DELETE FROM calendar_holidays WHERE kind = 'makeup';
ALTER TABLE calendar_holidays DROP COLUMN kind;
