-- +goose Up
-- Intent is committed before any spool/object creation. It does not weaken
-- verified-field constraints on media. Cleanup tombstones are retained.
CREATE TABLE media_upload_intents (
 media_id uuid PRIMARY KEY,
 storage_backend text NOT NULL CHECK (storage_backend IN ('local','s3')),
 original_key text NOT NULL CHECK (original_key ~ '^[a-f0-9-]{36}$'),
 name text NOT NULL CHECK (name ~ '\S'),
 state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','complete','cleanup')),
 deadline timestamptz NOT NULL,
 cleanup_attempts integer NOT NULL DEFAULT 0 CHECK (cleanup_attempts >= 0),
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(storage_backend,original_key)
);
CREATE INDEX media_upload_intents_due ON media_upload_intents(deadline,media_id) WHERE state <> 'complete';
-- +goose Down
DROP TABLE media_upload_intents;
