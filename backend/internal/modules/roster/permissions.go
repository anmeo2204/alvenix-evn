package roster

import "golang-core/backend/internal/shared/permission"

const (
	PermList    = "roster.list"
	PermRead    = "roster.read"
	PermUpdate  = "roster.update"
	PermSwap    = "roster.swap"
	PermApprove = "roster.approve"
)

func Permissions() []permission.Def {
	return permission.Actions("roster", permission.List, permission.Read, permission.Update, permission.Action{Name: "swap", Verb: "Request shift swaps"}, permission.Action{Name: "approve", Verb: "Approve shift swaps"})
}
