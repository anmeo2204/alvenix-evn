package identity

import "golang-core/backend/internal/shared/permission"

// Permissions owned by this module (see content/permissions.go for the pattern).
const (
	PermUsersRead              = "users.read"
	PermUsersManage            = "users.manage"
	PermUsersCredentialsManage = "users.credentials.manage"
)

// Permissions lists what the module registers with `permission-sync`.
func Permissions() []permission.Def {
	return []permission.Def{
		{Name: PermUsersRead, Description: "Read users"},
		{Name: PermUsersManage, Description: "Create users and manage account status"},
		{Name: PermUsersCredentialsManage, Description: "Manage user credentials and revoke sessions"},
	}
}
