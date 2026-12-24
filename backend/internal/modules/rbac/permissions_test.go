package rbac

import (
	"regexp"
	"slices"
	"testing"
)

func TestCatalogHasExactlyTheTwentyThreeV1Permissions(t *testing.T) {
	want := []Permission{
		"content.read", "content.create", "content.update", "content.delete", "content.publish",
		"roles.read", "roles.manage", "users.roles.read", "users.roles.manage",
		"users.read", "users.manage", "users.credentials.manage",
		"categories.read", "categories.manage", "tags.read", "tags.manage",
		"media.read",
		"media.upload",
		"media.update",
		"media.delete",
		"media.restore",
		"media.publish",
		"media.manage",
	}
	var got []Permission
	seen := map[Permission]bool{}
	for _, def := range Catalog() {
		if seen[def.Name] {
			t.Fatalf("duplicate permission %q", def.Name)
		}
		seen[def.Name] = true
		if def.Description == "" {
			t.Errorf("%q has no description", def.Name)
		}
		got = append(got, def.Name)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("catalog = %v, want %v", got, want)
	}
}

// TestSystemRoleMatrix compares every cell of the spec table
// (permission x admin/editor/viewer).
func TestCatalogIsACopy(t *testing.T) {
	Catalog()[0].Name = "changed"
	if Catalog()[0].Name != ContentRead {
		t.Fatal("callers can mutate the catalog")
	}
}

// Names are resource.action in lower snake case; a typo here would silently
// create a permission nobody checks.
func TestCatalogNamesAreResourceDotAction(t *testing.T) {
	re := regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)
	for _, def := range Catalog() {
		if !re.MatchString(string(def.Name)) {
			t.Errorf("permission %q is not resource.action", def.Name)
		}
	}
}
