-- +goose Up
-- Taxonomy owns these four tables. content_categories and content_tags carry a
-- foreign key to contents (approved exception X1); only the taxonomy module
-- writes them. Slugs of categories and tags are separate namespaces.
CREATE TABLE categories (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    name text NOT NULL,
    slug text NOT NULL,
    parent_id uuid NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT categories_pkey PRIMARY KEY (id),
    CONSTRAINT categories_slug_key UNIQUE (slug),
    -- \S rejects names made only of whitespace, tabs and newlines included.
    CONSTRAINT categories_name_check CHECK (name ~ '\S' AND char_length(name) <= 255),
    CONSTRAINT categories_slug_check CHECK (slug ~ '^[a-z0-9-]+$' AND char_length(slug) <= 255),
    CONSTRAINT categories_parent_not_self_check CHECK (parent_id <> id),
    -- No ON DELETE action: deleting a category that still has children fails.
    CONSTRAINT categories_parent_id_fkey FOREIGN KEY (parent_id) REFERENCES categories(id)
);
CREATE INDEX categories_parent_id_idx ON categories(parent_id);

CREATE TABLE tags (
    id uuid NOT NULL DEFAULT gen_random_uuid(),
    name text NOT NULL,
    slug text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT tags_pkey PRIMARY KEY (id),
    CONSTRAINT tags_slug_key UNIQUE (slug),
    CONSTRAINT tags_name_check CHECK (name ~ '\S' AND char_length(name) <= 255),
    CONSTRAINT tags_slug_check CHECK (slug ~ '^[a-z0-9-]+$' AND char_length(slug) <= 255)
);

CREATE TABLE content_categories (
    content_id uuid NOT NULL,
    category_id uuid NOT NULL,
    CONSTRAINT content_categories_pkey PRIMARY KEY (content_id, category_id),
    CONSTRAINT content_categories_content_id_fkey FOREIGN KEY (content_id) REFERENCES contents(id) ON DELETE CASCADE,
    CONSTRAINT content_categories_category_id_fkey FOREIGN KEY (category_id) REFERENCES categories(id) ON DELETE CASCADE
);
-- The primary key covers lookups by content; this covers lookups by category.
CREATE INDEX content_categories_category_id_idx ON content_categories(category_id);

CREATE TABLE content_tags (
    content_id uuid NOT NULL,
    tag_id uuid NOT NULL,
    CONSTRAINT content_tags_pkey PRIMARY KEY (content_id, tag_id),
    CONSTRAINT content_tags_content_id_fkey FOREIGN KEY (content_id) REFERENCES contents(id) ON DELETE CASCADE,
    CONSTRAINT content_tags_tag_id_fkey FOREIGN KEY (tag_id) REFERENCES tags(id) ON DELETE CASCADE
);
-- The primary key covers lookups by content; this covers lookups by tag.
CREATE INDEX content_tags_tag_id_idx ON content_tags(tag_id);

-- +goose Down
DROP TABLE content_tags;
DROP TABLE content_categories;
DROP TABLE tags;
DROP TABLE categories;
