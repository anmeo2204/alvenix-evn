// Package rbac holds the RBAC permission catalog, the system-role matrix and
// the idempotent bootstrap service. It does not import Gin or any HTTP code.
package rbac

import "slices"

// Permission is a backend-defined permission name in resource.action form.
type Permission string

const (
	UsersRead              Permission = "users.read"
	UsersManage            Permission = "users.manage"
	UsersCredentialsManage Permission = "users.credentials.manage"
	ContentRead            Permission = "content.read"
	ContentCreate          Permission = "content.create"
	ContentUpdate          Permission = "content.update"
	ContentDelete          Permission = "content.delete"
	ContentPublish         Permission = "content.publish"
	RolesRead              Permission = "roles.read"
	RolesManage            Permission = "roles.manage"
	UsersRolesRead         Permission = "users.roles.read"
	UsersRolesManage       Permission = "users.roles.manage"
	CategoriesRead         Permission = "categories.read"
	CategoriesManage       Permission = "categories.manage"
	TagsRead               Permission = "tags.read"
	TagsManage             Permission = "tags.manage"
	MediaRead              Permission = "media.read"
	MediaUpload            Permission = "media.upload"
	MediaUpdate            Permission = "media.update"
	MediaDelete            Permission = "media.delete"
	MediaRestore           Permission = "media.restore"
	MediaPublish           Permission = "media.publish"
	MediaManage            Permission = "media.manage"
)

// System role names. Bootstrap owns these roles and their mappings.
const (
	RoleAdmin  = "admin"
	RoleEditor = "editor"
	RoleViewer = "viewer"
)

// RoleDeveloper is seeded and is not part of the system-role matrix.
// A user who holds this role is allowed every catalog permission without a
// row in role_permissions. The check is case-insensitive and lives in the
// PostgreSQL permission query.
const RoleDeveloper = "developer"

// PermissionDef is one catalog entry.
type PermissionDef struct {
	Name        Permission
	Description string
}

// SystemRole is a role whose permission set is fixed by code.
type SystemRole struct {
	Name        string
	Description string
	Permissions []Permission
}

var catalog = []PermissionDef{
	{ContentRead, "Read content"},
	{ContentCreate, "Create content"},
	{ContentUpdate, "Update content"},
	{ContentDelete, "Delete content"},
	{ContentPublish, "Publish, schedule, unpublish, archive and restore content"},
	{RolesRead, "Read roles and their permissions"},
	{RolesManage, "Create, update and delete custom roles"},
	{UsersRolesRead, "Read the roles assigned to users"},
	{UsersRolesManage, "Assign and revoke user roles"},
	{UsersRead, "Read users"}, {UsersManage, "Create users and manage account status"}, {UsersCredentialsManage, "Manage user credentials and revoke sessions"},
	{CategoriesRead, "Read categories"},
	{CategoriesManage, "Create, update and delete categories"},
	{TagsRead, "Read tags"},
	{TagsManage, "Create, update and delete tags"},
	{MediaRead, "Read media"},
	{MediaUpload, "Upload media"},
	{MediaUpdate, "Update media"},
	{MediaDelete, "Delete media"},
	{MediaRestore, "Restore media"},
	{MediaPublish, "Publish media"},
	{MediaManage, "Manage media"},
}

var systemRoles = []SystemRole{
	{RoleAdmin, "Full access to content, roles and user roles", []Permission{
		ContentRead, ContentCreate, ContentUpdate, ContentDelete, ContentPublish,
		RolesRead, RolesManage, UsersRolesRead, UsersRolesManage, UsersRead, UsersManage, UsersCredentialsManage,
		CategoriesRead, CategoriesManage, TagsRead, TagsManage,
		MediaRead, MediaUpload, MediaUpdate, MediaDelete, MediaRestore, MediaPublish, MediaManage,
	}},
	{RoleEditor, "Read, create and update content", []Permission{
		ContentRead, ContentCreate, ContentUpdate, ContentPublish,
		CategoriesRead, CategoriesManage, TagsRead, TagsManage,
		MediaRead, MediaUpload, MediaUpdate,
	}},
	{RoleViewer, "Read content", []Permission{ContentRead, CategoriesRead, TagsRead, MediaRead}},
}

// Catalog returns the v1 permission catalog in a stable order.
func Catalog() []PermissionDef { return slices.Clone(catalog) }

// SystemRoles returns the system roles with their exact permission sets.
func SystemRoles() []SystemRole {
	out := slices.Clone(systemRoles)
	for i := range out {
		out[i].Permissions = slices.Clone(out[i].Permissions)
	}
	return out
}

// IsCataloged reports whether p is in the v1 permission catalog.
func IsCataloged(p Permission) bool {
	return slices.ContainsFunc(catalog, func(d PermissionDef) bool { return d.Name == p })
}
