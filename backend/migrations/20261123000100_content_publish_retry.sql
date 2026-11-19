-- +goose Up
ALTER TABLE contents
 ADD COLUMN publish_attempts integer NOT NULL DEFAULT 0 CHECK (publish_attempts BETWEEN 0 AND 31),
 ADD COLUMN publish_retry_at timestamptz,
 ADD COLUMN publish_error text CHECK (publish_error IS NULL OR publish_error = 'media_unavailable');

-- +goose Down
ALTER TABLE contents DROP COLUMN publish_attempts, DROP COLUMN publish_retry_at, DROP COLUMN publish_error;
