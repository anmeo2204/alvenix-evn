package content

import "golang-core/backend/internal/shared/permission"

// Permissions owned by this module. Untyped constants so handlers can pass
// them wherever rbac.Permission is expected without this package importing rbac.
// Publish covers every lifecycle route (publish, schedule, unpublish, archive,
// restore from archive); Restore is only for soft-deleted content.
const (
	PermList    = "content.list"
	PermRead    = "content.read"
	PermCreate  = "content.create"
	PermUpdate  = "content.update"
	PermDelete  = "content.delete"
	PermRestore = "content.restore"
	PermPurge   = "content.purge"
	PermPublish = "content.publish"
)

// Permissions lists what the module registers with `permission-sync`.
func Permissions() []permission.Def {
	return permission.Resource("content", permission.Action{Name: "publish", Verb: "Publish"})
}
