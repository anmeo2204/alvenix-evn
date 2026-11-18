-- +goose Up
-- Metadata only. Storage keys are independent of public UUID identity.
CREATE TABLE media_folders (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    parent_id uuid REFERENCES media_folders(id) ON DELETE RESTRICT,
    name text NOT NULL CHECK (name ~ '\S'),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT media_folders_parent_check CHECK (parent_id <> id)
);
CREATE INDEX media_folders_parent_id_idx ON media_folders(parent_id);

CREATE TABLE media (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    storage_backend text NOT NULL CHECK (storage_backend ~ '\S'),
    original_key text NOT NULL CHECK (original_key ~ '\S'),
    name text NOT NULL CHECK (name ~ '\S'),
    verified_mime text NOT NULL CHECK (verified_mime ~ '\S'),
    bytes bigint NOT NULL CHECK (bytes >= 0),
    checksum text NOT NULL CHECK (checksum ~ '\S'),
    kind text NOT NULL CHECK (kind IN ('image', 'pdf', 'document')),
    visibility text NOT NULL DEFAULT 'private' CHECK (visibility IN ('private', 'public')),
    status text NOT NULL DEFAULT 'uploading' CHECK (status IN ('uploading', 'processing', 'ready', 'failed')),
    folder_id uuid REFERENCES media_folders(id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz,
    retention_until timestamptz,
    CONSTRAINT media_original_storage_key UNIQUE (storage_backend, original_key)
);
CREATE INDEX media_live_lookup_idx ON media(folder_id, created_at DESC, id DESC) WHERE deleted_at IS NULL;

CREATE TABLE media_variants (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    media_id uuid NOT NULL REFERENCES media(id) ON DELETE RESTRICT,
    variant_key text NOT NULL CHECK (variant_key ~ '\S'),
    storage_backend text NOT NULL CHECK (storage_backend ~ '\S'),
    storage_key text NOT NULL CHECK (storage_key ~ '\S'),
    verified_mime text NOT NULL CHECK (verified_mime ~ '\S'),
    bytes bigint NOT NULL CHECK (bytes >= 0),
    checksum text NOT NULL CHECK (checksum ~ '\S'),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT media_variants_media_key UNIQUE (media_id, variant_key)
);

CREATE TABLE media_jobs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    media_id uuid NOT NULL REFERENCES media(id) ON DELETE RESTRICT,
    job_type text NOT NULL CHECK (job_type ~ '\S' AND char_length(job_type) <= 100),
    status text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'succeeded', 'failed')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    run_after timestamptz NOT NULL DEFAULT now(),
    lease_until timestamptz,
    claim_token uuid,
    -- Writers must supply sanitized codes/messages, never credentials, raw
    -- exception payloads or stack traces. These are bounded summaries only.
    safe_error_code text CHECK (char_length(safe_error_code) <= 64),
    safe_error_message text CHECK (char_length(safe_error_message) <= 500),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX media_jobs_active_key ON media_jobs(media_id, job_type) WHERE status IN ('queued', 'running');
CREATE INDEX media_jobs_due_idx ON media_jobs(run_after, id) WHERE status = 'queued';
CREATE INDEX media_jobs_media_id_idx ON media_jobs(media_id);

CREATE TABLE content_media (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    content_id uuid NOT NULL REFERENCES contents(id) ON DELETE RESTRICT,
    media_id uuid NOT NULL REFERENCES media(id) ON DELETE RESTRICT,
    role text NOT NULL CHECK (role IN ('featured', 'gallery', 'attachment', 'embedded')),
    position integer NOT NULL DEFAULT 0 CHECK (position >= 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT content_media_pair_role_key UNIQUE (content_id, media_id, role)
);
CREATE UNIQUE INDEX content_media_featured_key ON content_media(content_id) WHERE role = 'featured';
CREATE INDEX content_media_media_id_idx ON content_media(media_id);

-- +goose Down
-- Destructive: never run against a database containing data.
DROP TABLE content_media;
DROP TABLE media_jobs;
DROP TABLE media_variants;
DROP TABLE media;
DROP TABLE media_folders;
