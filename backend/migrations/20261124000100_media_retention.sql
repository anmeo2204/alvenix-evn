-- +goose Up
ALTER TABLE media ADD COLUMN purged_at timestamptz;
CREATE INDEX media_due_retention_idx ON media(retention_until, id)
    WHERE deleted_at IS NOT NULL AND purged_at IS NULL;

-- +goose Down
DROP INDEX media_due_retention_idx;
ALTER TABLE media DROP COLUMN purged_at;
