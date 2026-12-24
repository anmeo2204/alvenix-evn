// Package rbac holds the RBAC permission catalog, the system-role matrix and
// the idempotent bootstrap service. It does not import Gin or any HTTP code.
package rbac

import (
	"slices"

	"golang-core/backend/internal/modules/content"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/media"
	"golang-core/backend/internal/modules/taxonomy"
	"golang-core/backend/internal/shared/permission"
)

// Permission is a backend-defined permission name in resource.action form.
type Permission string

const (
	UsersRead              Permission = identity.PermUsersRead
	UsersManage            Permission = identity.PermUsersManage
	UsersCredentialsManage Permission = identity.PermUsersCredentialsManage
	ContentRead            Permission = content.PermRead
	ContentCreate          Permission = content.PermCreate
	ContentUpdate          Permission = content.PermUpdate
	ContentDelete          Permission = content.PermDelete
	ContentPublish         Permission = content.PermPublish
	RolesRead              Permission = "roles.read"
	RolesManage            Permission = "roles.manage"
	UsersRolesRead         Permission = "users.roles.read"
	UsersRolesManage       Permission = "users.roles.manage"
	CategoriesRead         Permission = taxonomy.PermCategoriesRead
	CategoriesManage       Permission = taxonomy.PermCategoriesManage
	TagsRead               Permission = taxonomy.PermTagsRead
	TagsManage             Permission = taxonomy.PermTagsManage
	MediaRead              Permission = media.PermRead
	MediaUpload            Permission = media.PermUpload
	MediaUpdate            Permission = media.PermUpdate
	MediaDelete            Permission = media.PermDelete
	MediaRestore           Permission = media.PermRestore
	MediaPublish           Permission = media.PermPublish
	MediaManage            Permission = media.PermManage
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

// catalog is assembled from what each module declares (its own permissions.go),
// plus the roles permissions rbac owns. The order is the API/UI order: add a
// module by appending its Permissions() here.
var catalog = join(
	content.Permissions(),
	[]permission.Def{
		{Name: string(RolesRead), Description: "Read roles and their permissions"},
		{Name: string(RolesManage), Description: "Create, update and delete custom roles"},
		{Name: string(UsersRolesRead), Description: "Read the roles assigned to users"},
		{Name: string(UsersRolesManage), Description: "Assign and revoke user roles"},
	},
	identity.Permissions(),
	taxonomy.Permissions(),
	media.Permissions(),
)

func join(groups ...[]permission.Def) []PermissionDef {
	var out []PermissionDef
	for _, g := range groups {
		for _, d := range g {
			out = append(out, PermissionDef{Name: Permission(d.Name), Description: d.Description})
		}
	}
	return out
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
