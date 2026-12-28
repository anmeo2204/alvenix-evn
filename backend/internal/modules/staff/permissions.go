package staff

import "golang-core/backend/internal/shared/permission"

const (
	PermList   = "staff.list"
	PermRead   = "staff.read"
	PermCreate = "staff.create"
	PermUpdate = "staff.update"
)

func Permissions() []permission.Def {
	return permission.Actions("staff", permission.List, permission.Read, permission.Create, permission.Update)
}
