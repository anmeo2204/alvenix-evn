-- +goose Up
CREATE TABLE roles (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name varchar(100) NOT NULL,
    description text,
    is_system boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
-- Role names are unique ignoring case. This index is the only uniqueness on
-- roles.name; a plain UNIQUE(name) would be a redundant second index.
CREATE UNIQUE INDEX roles_name_lower_key ON roles (lower(name));

CREATE TABLE permissions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name varchar(150) NOT NULL CONSTRAINT permissions_name_key UNIQUE,
    description text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE user_roles (
    user_id uuid NOT NULL CONSTRAINT user_roles_user_id_fkey REFERENCES users(id) ON DELETE CASCADE,
    role_id uuid NOT NULL CONSTRAINT user_roles_role_id_fkey REFERENCES roles(id) ON DELETE CASCADE,
    CONSTRAINT user_roles_pkey PRIMARY KEY (user_id, role_id)
);
-- The primary key covers lookups by user; this covers lookups by role.
CREATE INDEX user_roles_role_id_idx ON user_roles(role_id);

CREATE TABLE role_permissions (
    role_id uuid NOT NULL CONSTRAINT role_permissions_role_id_fkey REFERENCES roles(id) ON DELETE CASCADE,
    permission_id uuid NOT NULL CONSTRAINT role_permissions_permission_id_fkey REFERENCES permissions(id) ON DELETE CASCADE,
    CONSTRAINT role_permissions_pkey PRIMARY KEY (role_id, permission_id)
);
-- The primary key covers lookups by role; this covers lookups by permission.
CREATE INDEX role_permissions_permission_id_idx ON role_permissions(permission_id);

-- +goose Down
DROP TABLE role_permissions;
DROP TABLE user_roles;
DROP TABLE permissions;
DROP TABLE roles;
