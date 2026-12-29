// Package rbactest holds test fixtures only. The product has no built-in role
// besides developer; tests still need realistic permission bundles, so the
// former admin/editor/viewer matrix lives here as fixture data. Never import
// it from non-test code.
package rbactest

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/rbac"
)

// Fixture role names.
const (
	Admin  = "admin"
	Editor = "editor"
	Viewer = "viewer"
)

// Role is a named permission bundle used by tests.
type Role struct {
	Name        string
	Description string
	Permissions []rbac.Permission
}

// Roles returns the admin, editor and viewer bundles, in that order.
func Roles() []Role {
	return []Role{
		{Admin, "Full access to content, roles, staff, calendar and user roles", []rbac.Permission{
			rbac.ContentList, rbac.ContentRead, rbac.ContentCreate, rbac.ContentUpdate, rbac.ContentDelete, rbac.ContentRestore, rbac.ContentPurge, rbac.ContentPublish,
			rbac.CalendarList, rbac.CalendarRead, rbac.CalendarCreate, rbac.CalendarUpdate, rbac.CalendarDelete, rbac.CalendarPublish,
			rbac.Permission("staff.list"), rbac.Permission("staff.read"), rbac.Permission("staff.create"), rbac.Permission("staff.update"),
			rbac.Permission("roster.list"), rbac.Permission("roster.read"), rbac.Permission("roster.update"), rbac.Permission("roster.swap"), rbac.Permission("roster.approve"),
			rbac.Permission("rosterreport.read"), rbac.Permission("rosterreport.export"),
			rbac.RolesRead, rbac.RolesManage, rbac.UsersRolesRead, rbac.UsersRolesManage, rbac.UsersRead, rbac.UsersManage, rbac.UsersCredentialsManage,
			rbac.CategoriesList, rbac.CategoriesRead, rbac.CategoriesCreate, rbac.CategoriesUpdate, rbac.CategoriesDelete, rbac.CategoriesReorder,
			rbac.TagsList, rbac.TagsRead, rbac.TagsCreate, rbac.TagsUpdate, rbac.TagsDelete,
			rbac.MediaList, rbac.MediaRead, rbac.MediaCreate, rbac.MediaUpdate, rbac.MediaDelete, rbac.MediaRestore, rbac.MediaPurge, rbac.MediaPublish,
			rbac.MediaFoldersList, rbac.MediaFoldersCreate, rbac.MediaFoldersUpdate, rbac.MediaFoldersDelete,
		}},
		{Editor, "Read, create and update content", []rbac.Permission{
			rbac.ContentList, rbac.ContentRead, rbac.ContentCreate, rbac.ContentUpdate, rbac.ContentPublish,
			rbac.CategoriesList, rbac.CategoriesRead, rbac.CategoriesCreate, rbac.CategoriesUpdate, rbac.CategoriesDelete, rbac.CategoriesReorder,
			rbac.TagsList, rbac.TagsRead, rbac.TagsCreate, rbac.TagsUpdate, rbac.TagsDelete,
			rbac.MediaList, rbac.MediaRead, rbac.MediaCreate, rbac.MediaUpdate,
		}},
		{Viewer, "Read content", []rbac.Permission{rbac.ContentList, rbac.ContentRead, rbac.CategoriesList, rbac.CategoriesRead, rbac.TagsList, rbac.TagsRead, rbac.MediaList, rbac.MediaRead}},
	}
}

// Role returns the bundle with that name or panics (a test typo).
func ByName(name string) Role {
	for _, r := range Roles() {
		if r.Name == name {
			return r
		}
	}
	panic(fmt.Sprintf("rbactest: no fixture role %q", name))
}

// Sync registers the catalog and inserts the fixture roles as system roles with
// exactly their bundles. Idempotent. It returns role ids by name.
func Sync(ctx context.Context, pool *pgxpool.Pool) (map[string]string, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	for _, d := range rbac.Catalog() {
		if _, err := tx.Exec(ctx, `INSERT INTO permissions (name, description) VALUES ($1, $2) ON CONFLICT (name) DO NOTHING`, string(d.Name), d.Description); err != nil {
			return nil, err
		}
	}
	ids := map[string]string{}
	for _, r := range Roles() {
		if _, err := tx.Exec(ctx, `INSERT INTO roles (name, description, is_system) VALUES ($1, $2, true) ON CONFLICT (lower(name)) DO NOTHING`, r.Name, r.Description); err != nil {
			return nil, err
		}
		var id string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM roles WHERE lower(name) = $1`, r.Name).Scan(&id); err != nil {
			return nil, err
		}
		names := make([]string, len(r.Permissions))
		for i, p := range r.Permissions {
			names[i] = string(p)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM role_permissions WHERE role_id = $1`, id); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO role_permissions (role_id, permission_id) SELECT $1::uuid, id FROM permissions WHERE name = ANY($2::text[])`, id, names); err != nil {
			return nil, err
		}
		ids[r.Name] = id
	}
	return ids, tx.Commit(ctx)
}

// SyncAndGrantAdmin runs Sync and assigns the fixture admin role to the user
// with that (already normalized or not) email.
func SyncAndGrantAdmin(ctx context.Context, pool *pgxpool.Pool, email string) error {
	ids, err := Sync(ctx, pool)
	if err != nil {
		return err
	}
	tag, err := pool.Exec(ctx, `INSERT INTO user_roles (user_id, role_id) SELECT id, $2::uuid FROM users WHERE email = lower(btrim($1)) ON CONFLICT DO NOTHING`, email, ids[Admin])
	if err == nil && tag.RowsAffected() == 0 {
		var exists bool
		if err = pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE email = lower(btrim($1)))`, email).Scan(&exists); err == nil && !exists {
			err = fmt.Errorf("rbactest: no user %q", email)
		}
	}
	return err
}
