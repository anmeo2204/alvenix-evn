// Package permission is the declaration type a module uses to publish the
// permissions it owns. It depends on nothing, so module root packages can
// import it without importing rbac.
package permission

// Def is one permission a module owns: Name in resource.action form and a
// human-readable Description.
type Def struct {
	Name        string
	Description string
}
