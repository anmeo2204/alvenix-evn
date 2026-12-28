package rbac

import (
	"regexp"
	"slices"
	"testing"
)

func TestCatalogHasExactlyTheV1Permissions(t *testing.T) {
	want := []Permission{
		"content.list", "content.read", "content.create", "content.update", "content.delete", "content.restore", "content.purge", "content.publish",
		"calendar.list", "calendar.read", "calendar.create", "calendar.update", "calendar.delete", "calendar.publish",
		"roles.read", "roles.manage", "users.roles.read", "users.roles.manage",
		"users.read", "users.manage", "users.credentials.manage",
		"categories.list", "categories.read", "categories.create", "categories.update", "categories.delete", "categories.reorder",
		"tags.list", "tags.read", "tags.create", "tags.update", "tags.delete",
		"media.list", "media.read", "media.create", "media.update", "media.delete", "media.restore", "media.purge", "media.publish",
		"media_folders.list", "media_folders.create", "media_folders.update", "media_folders.delete",
		"staff.list", "staff.read", "staff.create", "staff.update",
		"roster.list", "roster.read", "roster.update", "roster.swap", "roster.approve",
		"rosterreport.read", "rosterreport.export",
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
	if Catalog()[0].Name != ContentList {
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
