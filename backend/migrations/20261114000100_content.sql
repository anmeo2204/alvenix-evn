-- +goose Up
CREATE TABLE contents (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    title text NOT NULL,
    slug text NOT NULL CONSTRAINT contents_slug_key UNIQUE,
    body text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT 'draft' CONSTRAINT contents_status_check CHECK (status IN ('draft', 'published')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT contents_title_check CHECK (btrim(title) <> '' AND char_length(title) <= 255),
    CONSTRAINT contents_slug_check CHECK (slug ~ '^[a-z0-9-]+$' AND char_length(slug) <= 255)
);
CREATE INDEX contents_status_created_at_idx ON contents(status, created_at DESC, id DESC);

-- +goose Down
DROP TABLE contents;
