-- +goose Up
-- media.manage only ever guarded the folder routes; it becomes media_folders.*.
INSERT INTO permissions (name, description) VALUES
    ('media_folders.read', 'Read media folders'),
    ('media_folders.create', 'Create media folders'),
    ('media_folders.update', 'Rename media folders'),
    ('media_folders.delete', 'Delete media folders')
ON CONFLICT (name) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT rp.role_id, n.id
FROM role_permissions rp
JOIN permissions o ON o.id = rp.permission_id AND o.name = 'media.manage'
JOIN permissions n ON n.name LIKE 'media\_folders.%'
ON CONFLICT DO NOTHING;

DELETE FROM permissions WHERE name = 'media.manage';

-- +goose Down
INSERT INTO permissions (name, description) VALUES ('media.manage', 'Manage media')
ON CONFLICT (name) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT DISTINCT rp.role_id, o.id
FROM role_permissions rp
JOIN permissions n ON n.id = rp.permission_id AND n.name LIKE 'media\_folders.%'
JOIN permissions o ON o.name = 'media.manage'
ON CONFLICT DO NOTHING;

DELETE FROM permissions WHERE name LIKE 'media\_folders.%';
