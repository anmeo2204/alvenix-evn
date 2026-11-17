-- +goose Up
ALTER TABLE contents ADD COLUMN deleted_at timestamptz NULL;

-- +goose Down
ALTER TABLE contents DROP COLUMN deleted_at;
