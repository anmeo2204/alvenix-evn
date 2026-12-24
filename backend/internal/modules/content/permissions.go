package content

import "golang-core/backend/internal/shared/permission"

// Permissions owned by this module. Untyped constants so handlers can pass
// them wherever rbac.Permission is expected without this package importing rbac.
const (
	PermRead    = "content.read"
	PermCreate  = "content.create"
	PermUpdate  = "content.update"
	PermDelete  = "content.delete"
	PermPublish = "content.publish"
)

// Permissions lists what the module registers with `permission-sync`.
func Permissions() []permission.Def {
	return []permission.Def{
		{Name: PermRead, Description: "Read content"},
		{Name: PermCreate, Description: "Create content"},
		{Name: PermUpdate, Description: "Update content"},
		{Name: PermDelete, Description: "Delete content"},
		{Name: PermPublish, Description: "Publish, schedule, unpublish, archive and restore content"},
	}
}
