package taxonomy

import "golang-core/backend/internal/shared/permission"

// Permissions owned by this module (see content/permissions.go for the pattern).
// One permission per action, so a role can create without deleting.
const (
	PermCategoriesRead    = "categories.read"
	PermCategoriesCreate  = "categories.create"
	PermCategoriesUpdate  = "categories.update"
	PermCategoriesDelete  = "categories.delete"
	PermCategoriesReorder = "categories.reorder"
	PermTagsRead          = "tags.read"
	PermTagsCreate        = "tags.create"
	PermTagsUpdate        = "tags.update"
	PermTagsDelete        = "tags.delete"
)

// Permissions lists what the module registers with `permission-sync`.
func Permissions() []permission.Def {
	return []permission.Def{
		{Name: PermCategoriesRead, Description: "Read categories"},
		{Name: PermCategoriesCreate, Description: "Create categories"},
		{Name: PermCategoriesUpdate, Description: "Update categories"},
		{Name: PermCategoriesDelete, Description: "Delete categories"},
		{Name: PermCategoriesReorder, Description: "Move and reorder categories"},
		{Name: PermTagsRead, Description: "Read tags"},
		{Name: PermTagsCreate, Description: "Create tags"},
		{Name: PermTagsUpdate, Description: "Update tags"},
		{Name: PermTagsDelete, Description: "Delete tags"},
	}
}
