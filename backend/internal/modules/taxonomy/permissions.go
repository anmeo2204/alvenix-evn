package taxonomy

import "golang-core/backend/internal/shared/permission"

// Permissions owned by this module (see content/permissions.go for the pattern).
const (
	PermCategoriesRead   = "categories.read"
	PermCategoriesManage = "categories.manage"
	PermTagsRead         = "tags.read"
	PermTagsManage       = "tags.manage"
)

// Permissions lists what the module registers with `permission-sync`.
func Permissions() []permission.Def {
	return []permission.Def{
		{Name: PermCategoriesRead, Description: "Read categories"},
		{Name: PermCategoriesManage, Description: "Create, update and delete categories"},
		{Name: PermTagsRead, Description: "Read tags"},
		{Name: PermTagsManage, Description: "Create, update and delete tags"},
	}
}
