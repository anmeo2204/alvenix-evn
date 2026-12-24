-- +goose Up
-- categories.manage and tags.manage become one permission per action. Roles that
-- held a manage permission keep the same reach through every replacement.
INSERT INTO permissions (name, description) VALUES
    ('categories.create', 'Create categories'),
    ('categories.update', 'Update categories'),
    ('categories.delete', 'Delete categories'),
    ('categories.reorder', 'Move and reorder categories'),
    ('tags.create', 'Create tags'),
    ('tags.update', 'Update tags'),
    ('tags.delete', 'Delete tags')
ON CONFLICT (name) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT rp.role_id, n.id
FROM role_permissions rp
JOIN permissions o ON o.id = rp.permission_id
JOIN (VALUES
    ('categories.manage', 'categories.create'),
    ('categories.manage', 'categories.update'),
    ('categories.manage', 'categories.delete'),
    ('categories.manage', 'categories.reorder'),
    ('tags.manage', 'tags.create'),
    ('tags.manage', 'tags.update'),
    ('tags.manage', 'tags.delete')
) AS m (old_name, new_name) ON m.old_name = o.name
JOIN permissions n ON n.name = m.new_name
ON CONFLICT DO NOTHING;

-- role_permissions rows of the old names go with them (ON DELETE CASCADE).
DELETE FROM permissions WHERE name IN ('categories.manage', 'tags.manage');

-- +goose Down
-- A role that held any of the split permissions gets the manage permission back.
INSERT INTO permissions (name, description) VALUES
    ('categories.manage', 'Create, update and delete categories'),
    ('tags.manage', 'Create, update and delete tags')
ON CONFLICT (name) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT DISTINCT rp.role_id, o.id
FROM role_permissions rp
JOIN permissions n ON n.id = rp.permission_id
JOIN permissions o ON o.name = CASE WHEN n.name LIKE 'categories.%' THEN 'categories.manage' ELSE 'tags.manage' END
WHERE n.name IN ('categories.create', 'categories.update', 'categories.delete', 'categories.reorder',
                 'tags.create', 'tags.update', 'tags.delete')
ON CONFLICT DO NOTHING;

DELETE FROM permissions WHERE name IN ('categories.create', 'categories.update', 'categories.delete',
    'categories.reorder', 'tags.create', 'tags.update', 'tags.delete');
