package rosterreport

import "golang-core/backend/internal/shared/permission"

const PermRead = "rosterreport.read"
const PermExport = "rosterreport.export"

func Permissions() []permission.Def {
	return permission.Actions("rosterreport", permission.Read, permission.Action{Name: "export", Verb: "Export"})
}
