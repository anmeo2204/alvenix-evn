package media

import "golang-core/backend/internal/shared/permission"

// Permissions owned by this module (see content/permissions.go for the pattern).
const (
	PermList    = "media.list"
	PermRead    = "media.read"
	PermCreate  = "media.create"
	PermUpdate  = "media.update"
	PermDelete  = "media.delete"
	PermRestore = "media.restore"
	PermPurge   = "media.purge"
	PermPublish = "media.publish"
	// Folders are their own resource: media_folders.*. They have no read-one
	// route and no soft delete, so they get only these four.
	PermFoldersList   = "media_folders.list"
	PermFoldersCreate = "media_folders.create"
	PermFoldersUpdate = "media_folders.update"
	PermFoldersDelete = "media_folders.delete"
)

// Permissions lists what the module registers with `permission-sync`.
func Permissions() []permission.Def {
	return append(
		permission.Resource("media", permission.Action{Name: "publish", Verb: "Publish"}),
		permission.Actions("media_folders", permission.List, permission.Create, permission.Update, permission.Delete)...,
	)
}
