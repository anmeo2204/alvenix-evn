// Package permission is the declaration type a module uses to publish the
// permissions it owns. It depends on nothing, so module root packages can
// import it without importing rbac.
package permission

import "strings"

// Def is one permission a module owns: Name in resource.action form and a
// human-readable Description.
type Def struct {
	Name        string
	Description string
}

// Action is one verb on a resource. Name is the part after the dot; Verb starts
// the description ("Restore" gives "Restore orders").
type Action struct{ Name, Verb string }

// Standard actions, modelled on Filament Shield. Every Resource gets them.
var (
	List    = Action{"list", "List"}       // view_any
	Read    = Action{"read", "Read"}       // view
	Create  = Action{"create", "Create"}   // create
	Update  = Action{"update", "Update"}   // update
	Delete  = Action{"delete", "Delete"}   // delete (soft delete)
	Restore = Action{"restore", "Restore"} // restore
	Purge   = Action{"purge", "Purge"}     // force_delete
)

// Optional actions: pass them to Resource when the module has the feature.
var (
	Reorder    = Action{"reorder", "Reorder"}
	Replicate  = Action{"replicate", "Replicate"}
	DeleteAny  = Action{"delete_any", "Bulk delete"}
	RestoreAny = Action{"restore_any", "Bulk restore"}
	PurgeAny   = Action{"purge_any", "Bulk purge"}
)

// Resource returns list, read, create, update, delete, restore and purge for
// resource, followed by any extra actions (optional ones above, or a module's
// own such as Action{"publish", "Publish"}). Use Actions for a resource that
// lacks some of the standard features (for example no soft delete).
func Resource(resource string, extra ...Action) []Def {
	return Actions(resource, append([]Action{List, Read, Create, Update, Delete, Restore, Purge}, extra...)...)
}

// Actions returns one Def per action. The description reads the resource with
// underscores as spaces ("media_folders" gives "List media folders").
func Actions(resource string, actions ...Action) []Def {
	label := strings.ReplaceAll(resource, "_", " ")
	defs := make([]Def, len(actions))
	for i, a := range actions {
		defs[i] = Def{Name: resource + "." + a.Name, Description: a.Verb + " " + label}
	}
	return defs
}
