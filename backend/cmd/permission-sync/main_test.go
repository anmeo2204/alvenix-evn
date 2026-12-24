package main

import (
	"io"
	"os"
	"strings"
	"testing"

	"golang-core/backend/internal/modules/rbac"
)

// The admin file must already hold the catalog: fails when a module declares a
// permission and nobody ran `permission-sync -ts`.
func TestAdminPermissionsFileMatchesCatalog(t *testing.T) {
	const path = "../../../admin/src/features/identity/permissions.ts"
	src, err := os.ReadFile(path)
	if err != nil {
		t.Skip("admin sources not present")
	}
	out, err := renderTS(string(src), rbac.Catalog())
	if err != nil {
		t.Fatal(err)
	}
	if out != string(src) {
		t.Fatal("admin permissions.ts is out of date; run: go run ./cmd/permission-sync -ts ../admin/src/features/identity/permissions.ts")
	}
}

func TestRenderTSNeedsMarkers(t *testing.T) {
	if _, err := renderTS("export const x = 1", rbac.Catalog()); err == nil || !strings.Contains(err.Error(), "markers") {
		t.Fatalf("err = %v", err)
	}
}

func TestParseArgs(t *testing.T) {
	if o, ok := parseArgs([]string{"-grant-developer", "a@b.c", "-ts", "x.ts"}, io.Discard); !ok || o.developerEmail != "a@b.c" || o.tsPath != "x.ts" {
		t.Fatalf("got %+v %v", o, ok)
	}
	for _, args := range [][]string{{"-grant-developer", " "}, {"extra"}, {"-unknown"}} {
		if _, ok := parseArgs(args, io.Discard); ok {
			t.Errorf("%v accepted", args)
		}
	}
}
