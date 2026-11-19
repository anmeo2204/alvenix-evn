-- +goose Up
CREATE TABLE media_variant_objects (
 storage_key uuid PRIMARY KEY,
 job_id uuid NOT NULL REFERENCES media_jobs(id),
 claim_token uuid NOT NULL,
 storage_backend text NOT NULL,
 variant_key text NOT NULL CHECK (variant_key IN ('thumbnail-v1','resize-v1','webp-v1')),
 published boolean NOT NULL DEFAULT false,
 cleanup_after timestamptz NOT NULL DEFAULT now(),
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(job_id,claim_token,variant_key)
);
CREATE INDEX media_variant_objects_cleanup ON media_variant_objects(cleanup_after) WHERE NOT published;
-- +goose Down
DROP TABLE media_variant_objects;
