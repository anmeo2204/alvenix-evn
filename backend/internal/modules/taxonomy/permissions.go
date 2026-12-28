package taxonomy

import "golang-core/backend/internal/shared/permission"

// Permissions owned by this module (see content/permissions.go for the pattern).
// One permission per action, so a role can create without deleting. Categories
// and tags are deleted for good, so they have no restore or purge.
const (
	PermCategoriesList    = "categories.list"
	PermCategoriesRead    = "categories.read"
	PermCategoriesCreate  = "categories.create"
	PermCategoriesUpdate  = "categories.update"
	PermCategoriesDelete  = "categories.delete"
	PermCategoriesReorder = "categories.reorder"
	PermTagsList          = "tags.list"
	PermTagsRead          = "tags.read"
	PermTagsCreate        = "tags.create"
	PermTagsUpdate        = "tags.update"
	PermTagsDelete        = "tags.delete"
)

// Permissions lists what the module registers with `permission-sync`.
func Permissions() []permission.Def {
	return append(
		permission.Actions("categories", permission.List, permission.Read, permission.Create, permission.Update, permission.Delete, permission.Reorder),
		permission.Actions("tags", permission.List, permission.Read, permission.Create, permission.Update, permission.Delete)...,
	)
}
