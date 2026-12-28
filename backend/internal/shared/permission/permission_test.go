package permission

import (
	"slices"
	"testing"
)

func TestResourceReturnsStandardSetThenExtras(t *testing.T) {
	defs := Resource("orders", Reorder, Action{"publish", "Publish"})
	var names []string
	for _, d := range defs {
		names = append(names, d.Name)
	}
	want := []string{"orders.list", "orders.read", "orders.create", "orders.update", "orders.delete",
		"orders.restore", "orders.purge", "orders.reorder", "orders.publish"}
	if !slices.Equal(names, want) {
		t.Fatalf("names = %v", names)
	}
	if defs[5].Description != "Restore orders" || defs[7].Description != "Reorder orders" {
		t.Fatalf("descriptions = %q, %q", defs[5].Description, defs[7].Description)
	}
}

func TestResourceDoesNotShareStateBetweenCalls(t *testing.T) {
	Resource("a", Reorder)
	if got := Resource("b"); len(got) != 7 {
		t.Fatalf("len = %d", len(got))
	}
}

func TestActionsLabelsUnderscoresAsSpaces(t *testing.T) {
	defs := Actions("media_folders", List, Delete)
	if defs[0].Name != "media_folders.list" || defs[0].Description != "List media folders" {
		t.Fatalf("def = %+v", defs[0])
	}
	if len(defs) != 2 {
		t.Fatalf("len = %d", len(defs))
	}
}
