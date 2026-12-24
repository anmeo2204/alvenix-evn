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
func TestSystemRoleMatrix(t *testing.T) {
	// columns: admin, editor, viewer
	matrix := map[Permission][3]bool{
		"users.read": {true, false, false}, "users.manage": {true, false, false}, "users.credentials.manage": {true, false, false},
		"media.read":    {true, true, true},
		"media.upload":  {true, true, false},
		"media.update":  {true, true, false},
		"media.delete":  {true, false, false},
		"media.restore": {true, false, false},
		"media.publish": {true, false, false},
		"media.manage":  {true, false, false},

		"content.read":       {true, true, true},
		"categories.read":    {true, true, true},
		"categories.manage":  {true, true, false},
		"tags.read":          {true, true, true},
		"tags.manage":        {true, true, false},
		"content.create":     {true, true, false},
		"content.update":     {true, true, false},
		"content.delete":     {true, false, false},
		"content.publish":    {true, true, false},
		"roles.read":         {true, false, false},
		"roles.manage":       {true, false, false},
		"users.roles.read":   {true, false, false},
		"users.roles.manage": {true, false, false},
	}
	roles := SystemRoles()
	if len(roles) != 3 || roles[0].Name != "admin" || roles[1].Name != "editor" || roles[2].Name != "viewer" {
		t.Fatalf("system roles: %+v", roles)
	}
	for _, def := range Catalog() {
		cells, ok := matrix[def.Name]
		if !ok {
			t.Fatalf("catalog permission %q missing from expected matrix", def.Name)
		}
		for i, role := range roles {
			if has := slices.Contains(role.Permissions, def.Name); has != cells[i] {
				t.Errorf("%s / %s = %v, want %v", def.Name, role.Name, has, cells[i])
			}
		}
	}
	for _, role := range roles {
		if role.Description == "" {
			t.Errorf("role %q has no description", role.Name)
		}
		seen := map[Permission]bool{}
		for _, p := range role.Permissions {
			if seen[p] {
				t.Errorf("role %q lists %q twice", role.Name, p)
			}
			seen[p] = true
		}
	}
}

func TestCatalogAndRolesAreCopies(t *testing.T) {
	Catalog()[0].Name = "changed"
	SystemRoles()[0].Permissions[0] = "changed"
	SystemRoles()[1].Name = "changed"
	if Catalog()[0].Name != ContentRead || SystemRoles()[0].Permissions[0] != ContentRead || SystemRoles()[1].Name != RoleEditor {
		t.Fatal("callers can mutate the catalog or the system-role matrix")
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
