package calendar

import "golang-core/backend/internal/shared/permission"

const (
	PermList    = "calendar.list"
	PermRead    = "calendar.read"
	PermCreate  = "calendar.create"
	PermUpdate  = "calendar.update"
	PermDelete  = "calendar.delete"
	PermPublish = "calendar.publish"
)

func Permissions() []permission.Def {
	return permission.Actions("calendar", permission.List, permission.Read, permission.Create, permission.Update, permission.Delete, permission.Action{Name: "publish", Verb: "Publish"})
}
