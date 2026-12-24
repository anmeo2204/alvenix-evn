package media

import "golang-core/backend/internal/shared/permission"

// Permissions owned by this module (see content/permissions.go for the pattern).
const (
	PermRead    = "media.read"
	PermUpload  = "media.upload"
	PermUpdate  = "media.update"
	PermDelete  = "media.delete"
	PermRestore = "media.restore"
	PermPublish = "media.publish"
	PermManage  = "media.manage"
)

// Permissions lists what the module registers with `permission-sync`.
func Permissions() []permission.Def {
	return []permission.Def{
		{Name: PermRead, Description: "Read media"},
		{Name: PermUpload, Description: "Upload media"},
		{Name: PermUpdate, Description: "Update media"},
		{Name: PermDelete, Description: "Delete media"},
		{Name: PermRestore, Description: "Restore media"},
		{Name: PermPublish, Description: "Publish media"},
		{Name: PermManage, Description: "Manage media"},
	}
}
