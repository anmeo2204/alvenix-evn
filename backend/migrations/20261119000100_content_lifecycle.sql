-- +goose Up
-- Content lifecycle: draft, scheduled, published, archived.
--
-- WARNING: Down loses lifecycle information. Scheduled and archived entries
-- become draft, and scheduled_at and published_at (the schedule, the archived
-- state and the publish time) are dropped. Run Down only in the isolated
-- random schema of a test, never on a development database or one with data.

ALTER TABLE contents DROP CONSTRAINT contents_status_check;

ALTER TABLE contents
    ADD COLUMN scheduled_at timestamptz NULL,
    ADD COLUMN published_at timestamptz NULL;

-- Rows published before this migration get the best known publish time.
UPDATE contents SET published_at = updated_at WHERE status = 'published';

ALTER TABLE contents
    ADD CONSTRAINT contents_status_check CHECK (status IN ('draft', 'scheduled', 'published', 'archived'));

-- scheduled_at is set exactly when status is scheduled, published_at exactly
-- when status is published.
ALTER TABLE contents
    ADD CONSTRAINT contents_lifecycle_check CHECK (
        ((status = 'scheduled') = (scheduled_at IS NOT NULL))
        AND ((status = 'published') = (published_at IS NOT NULL))
    );

-- Serves the scheduled-publishing worker: due entries in schedule order.
CREATE INDEX contents_scheduled_at_idx ON contents (scheduled_at, id)
    WHERE status = 'scheduled' AND deleted_at IS NULL;

-- +goose Down
-- WARNING: Down loses lifecycle information (the schedule, the archived state
-- and the publish time), see the warning at the top of the Up section.
-- The status change must run before the CHECK constraints and columns are
-- dropped. The two columns are cleared in the same statement so the lifecycle
-- CHECK still holds for the rewritten rows.
UPDATE contents SET status = 'draft', scheduled_at = NULL, published_at = NULL
    WHERE status IN ('scheduled', 'archived');

DROP INDEX contents_scheduled_at_idx;
ALTER TABLE contents DROP CONSTRAINT contents_lifecycle_check;
ALTER TABLE contents DROP CONSTRAINT contents_status_check;
ALTER TABLE contents DROP COLUMN scheduled_at, DROP COLUMN published_at;
ALTER TABLE contents
    ADD CONSTRAINT contents_status_check CHECK (status IN ('draft', 'published'));
