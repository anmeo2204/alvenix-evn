-- +goose Up
-- Standard action set (list, read, create, update, delete, restore, purge):
--   * read guarded both the list and the detail routes, so list is granted to every holder of read;
--   * content.delete and media.delete also guarded restore and purge, so those go to their holders;
--   * media.upload and media_folders.read are renamed in place, so their grants carry over.
UPDATE permissions SET name = 'media.create', description = 'Create media' WHERE name = 'media.upload';
UPDATE permissions SET name = 'media_folders.list', description = 'List media folders' WHERE name = 'media_folders.read';
UPDATE permissions SET description = 'Publish content' WHERE name = 'content.publish';
UPDATE permissions SET description = 'Reorder categories' WHERE name = 'categories.reorder';

INSERT INTO permissions (name, description) VALUES
    ('content.list', 'List content'),
    ('content.restore', 'Restore content'),
    ('content.purge', 'Purge content'),
    ('categories.list', 'List categories'),
    ('tags.list', 'List tags'),
    ('media.list', 'List media'),
    ('media.purge', 'Purge media')
ON CONFLICT (name) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT rp.role_id, n.id
FROM role_permissions rp
JOIN permissions o ON o.id = rp.permission_id
JOIN permissions n ON n.name = CASE o.name
    WHEN 'content.read' THEN 'content.list'
    WHEN 'categories.read' THEN 'categories.list'
    WHEN 'tags.read' THEN 'tags.list'
    WHEN 'media.read' THEN 'media.list'
    WHEN 'media.delete' THEN 'media.purge'
END
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT rp.role_id, n.id
FROM role_permissions rp
JOIN permissions o ON o.id = rp.permission_id AND o.name = 'content.delete'
JOIN permissions n ON n.name IN ('content.restore', 'content.purge')
ON CONFLICT DO NOTHING;

-- +goose Down
-- A role that holds a new permission gets the old permission that guarded the same routes.
INSERT INTO role_permissions (role_id, permission_id)
SELECT rp.role_id, o.id
FROM role_permissions rp
JOIN permissions n ON n.id = rp.permission_id
JOIN permissions o ON o.name = CASE n.name
    WHEN 'content.list' THEN 'content.read'
    WHEN 'categories.list' THEN 'categories.read'
    WHEN 'tags.list' THEN 'tags.read'
    WHEN 'media.list' THEN 'media.read'
    WHEN 'content.restore' THEN 'content.delete'
    WHEN 'content.purge' THEN 'content.delete'
    WHEN 'media.purge' THEN 'media.delete'
END
ON CONFLICT DO NOTHING;

DELETE FROM permissions WHERE name IN (
    'content.list', 'content.restore', 'content.purge', 'categories.list', 'tags.list', 'media.list', 'media.purge');

UPDATE permissions SET name = 'media.upload', description = 'Upload media' WHERE name = 'media.create';
UPDATE permissions SET name = 'media_folders.read', description = 'Read media folders' WHERE name = 'media_folders.list';
UPDATE permissions SET description = 'Publish, schedule, unpublish, archive and restore content' WHERE name = 'content.publish';
UPDATE permissions SET description = 'Move and reorder categories' WHERE name = 'categories.reorder';
