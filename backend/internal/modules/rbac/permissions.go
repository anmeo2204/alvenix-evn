// Package rbac holds the RBAC permission catalog, the system-role matrix and
// the idempotent bootstrap service. It does not import Gin or any HTTP code.
package rbac

import "slices"

// Permission is a backend-defined permission name in resource.action form.
type Permission string

const (
	ContentRead      Permission = "content.read"
	ContentCreate    Permission = "content.create"
	ContentUpdate    Permission = "content.update"
	ContentDelete    Permission = "content.delete"
	RolesRead        Permission = "roles.read"
	RolesManage      Permission = "roles.manage"
	UsersRolesRead   Permission = "users.roles.read"
	UsersRolesManage Permission = "users.roles.manage"
)

// System role names. Bootstrap owns these roles and their mappings.
const (
	RoleAdmin  = "admin"
	RoleEditor = "editor"
	RoleViewer = "viewer"
)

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
	{RolesRead, "Read roles and their permissions"},
	{RolesManage, "Create, update and delete custom roles"},
	{UsersRolesRead, "Read the roles assigned to users"},
	{UsersRolesManage, "Assign and revoke user roles"},
}

var systemRoles = []SystemRole{
	{RoleAdmin, "Full access to content, roles and user roles", []Permission{
		ContentRead, ContentCreate, ContentUpdate, ContentDelete,
		RolesRead, RolesManage, UsersRolesRead, UsersRolesManage,
	}},
	{RoleEditor, "Read, create and update content", []Permission{
		ContentRead, ContentCreate, ContentUpdate,
	}},
	{RoleViewer, "Read content", []Permission{ContentRead}},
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
