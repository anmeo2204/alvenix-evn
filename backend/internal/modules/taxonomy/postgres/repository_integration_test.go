package postgres

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"golang-core/backend/internal/modules/taxonomy"
)

const missingID = "00000000-0000-4000-8000-000000000000"

func categoryIDs(items []taxonomy.Category) []string {
	out := []string{}
	for _, c := range items {
		out = append(out, c.ID)
	}
	return out
}

func tagIDs(items []taxonomy.Tag) []string {
	out := []string{}
	for _, tag := range items {
		out = append(out, tag.ID)
	}
	return out
}

func requireUTC(t *testing.T, stamps ...time.Time) {
	t.Helper()
	for _, ts := range stamps {
		if ts.Location() != time.UTC || ts.IsZero() {
			t.Fatalf("timestamp %v (%v) is not a set UTC time", ts, ts.Location())
		}
	}
}

func TestIntegrationCategoryCreateGetUpdateDelete(t *testing.T) {
	ctx, _, repo := newRepo(t)

	root := mustCategory(t, repo, " Root ", "root", nil)
	if len(root.ID) != 36 || root.ID != strings.ToLower(root.ID) || root.Name != " Root " || root.Slug != "root" || root.ParentID != nil {
		t.Fatalf("root = %+v", root)
	}
	requireUTC(t, root.CreatedAt, root.UpdatedAt)
	child := mustCategory(t, repo, "Child", "child", &root.ID)
	if child.ParentID == nil || *child.ParentID != root.ID {
		t.Fatalf("child = %+v", child)
	}

	got, err := repo.CategoryByID(ctx, strings.ToUpper(root.ID))
	if err != nil || got.ID != root.ID || got.Name != root.Name || got.ParentID != nil || !got.CreatedAt.Equal(root.CreatedAt) || !got.UpdatedAt.Equal(root.UpdatedAt) {
		t.Fatalf("get = %+v, %v", got, err)
	}
	if got, err = repo.CategoryByID(ctx, child.ID); err != nil || got.ParentID == nil || *got.ParentID != root.ID {
		t.Fatalf("get child = %+v, %v", got, err)
	}
	if _, err := repo.CategoryByID(ctx, missingID); !errors.Is(err, taxonomy.ErrCategoryNotFound) {
		t.Fatalf("missing id: %v", err)
	}

	// Name only: slug and parent stay, updated_at moves, created_at does not.
	renamed, err := repo.UpdateCategory(ctx, child.ID, taxonomy.CategoryUpdate{Name: str("Renamed")})
	if err != nil || renamed.Name != "Renamed" || renamed.Slug != "child" || renamed.ParentID == nil || *renamed.ParentID != root.ID {
		t.Fatalf("rename = %+v, %v", renamed, err)
	}
	if !renamed.UpdatedAt.After(child.UpdatedAt) || !renamed.CreatedAt.Equal(child.CreatedAt) {
		t.Fatalf("timestamps after rename: created %v updated %v (was %v)", renamed.CreatedAt, renamed.UpdatedAt, child.UpdatedAt)
	}
	requireUTC(t, renamed.CreatedAt, renamed.UpdatedAt)
	// Slug only.
	reslugged, err := repo.UpdateCategory(ctx, child.ID, taxonomy.CategoryUpdate{Slug: str("child-2")})
	if err != nil || reslugged.Slug != "child-2" || reslugged.Name != "Renamed" || reslugged.ParentID == nil {
		t.Fatalf("reslug = %+v, %v", reslugged, err)
	}
	// Empty update changes nothing but updated_at.
	touched, err := repo.UpdateCategory(ctx, child.ID, taxonomy.CategoryUpdate{})
	if err != nil || touched.Name != reslugged.Name || touched.Slug != reslugged.Slug || *touched.ParentID != root.ID || !touched.UpdatedAt.After(reslugged.UpdatedAt) {
		t.Fatalf("empty update = %+v, %v", touched, err)
	}

	// Parent: unchanged when not set, moved, then set to NULL.
	other := mustCategory(t, repo, "Other", "other", nil)
	moved, err := repo.UpdateCategory(ctx, child.ID, taxonomy.CategoryUpdate{Parent: taxonomy.ParentChange{Set: true, ID: &other.ID}})
	if err != nil || moved.ParentID == nil || *moved.ParentID != other.ID || moved.Name != "Renamed" {
		t.Fatalf("move = %+v, %v", moved, err)
	}
	if !moved.UpdatedAt.After(touched.UpdatedAt) || !moved.CreatedAt.Equal(child.CreatedAt) {
		t.Fatalf("timestamps after move: created %v updated %v (was %v)", moved.CreatedAt, moved.UpdatedAt, touched.UpdatedAt)
	}
	requireUTC(t, moved.CreatedAt, moved.UpdatedAt)
	// ID is ignored while Set is false.
	same, err := repo.UpdateCategory(ctx, child.ID, taxonomy.CategoryUpdate{Name: str("Same"), Parent: taxonomy.ParentChange{ID: &root.ID}})
	if err != nil || same.ParentID == nil || *same.ParentID != other.ID {
		t.Fatalf("unset parent change = %+v, %v", same, err)
	}
	rooted, err := repo.UpdateCategory(ctx, child.ID, taxonomy.CategoryUpdate{Parent: taxonomy.ParentChange{Set: true}})
	if err != nil || rooted.ParentID != nil || rooted.Name != "Same" {
		t.Fatalf("set NULL = %+v, %v", rooted, err)
	}
	if !rooted.UpdatedAt.After(same.UpdatedAt) || !rooted.CreatedAt.Equal(child.CreatedAt) {
		t.Fatalf("timestamps after set NULL: created %v updated %v (was %v)", rooted.CreatedAt, rooted.UpdatedAt, same.UpdatedAt)
	}
	requireUTC(t, rooted.CreatedAt, rooted.UpdatedAt)
	if got, err = repo.CategoryByID(ctx, child.ID); err != nil || got.ParentID != nil {
		t.Fatalf("stored parent after NULL = %+v, %v", got, err)
	}
	// Setting NULL on a root is fine.
	if _, err = repo.UpdateCategory(ctx, child.ID, taxonomy.CategoryUpdate{Parent: taxonomy.ParentChange{Set: true}}); err != nil {
		t.Fatalf("set NULL on a root: %v", err)
	}

	// Delete a leaf, then it is gone.
	if err := repo.DeleteCategory(ctx, child.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CategoryByID(ctx, child.ID); !errors.Is(err, taxonomy.ErrCategoryNotFound) {
		t.Fatalf("deleted category: %v", err)
	}
	if err := repo.DeleteCategory(ctx, child.ID); !errors.Is(err, taxonomy.ErrCategoryNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	if _, err := repo.UpdateCategory(ctx, missingID, taxonomy.CategoryUpdate{Name: str("x")}); !errors.Is(err, taxonomy.ErrCategoryNotFound) {
		t.Fatalf("update missing: %v", err)
	}
	if _, err := repo.UpdateCategory(ctx, missingID, taxonomy.CategoryUpdate{Parent: taxonomy.ParentChange{Set: true}}); !errors.Is(err, taxonomy.ErrCategoryNotFound) {
		t.Fatalf("set NULL on missing: %v", err)
	}
	// The target is reported before the parent.
	if _, err := repo.UpdateCategory(ctx, missingID, taxonomy.CategoryUpdate{Parent: taxonomy.ParentChange{Set: true, ID: &root.ID}}); !errors.Is(err, taxonomy.ErrCategoryNotFound) {
		t.Fatalf("move missing: %v", err)
	}
	if _, err := repo.UpdateCategory(ctx, missingID, taxonomy.CategoryUpdate{Parent: taxonomy.ParentChange{Set: true, ID: str(missingID)}}); !errors.Is(err, taxonomy.ErrCategoryNotFound) {
		t.Fatalf("move missing under missing: %v", err)
	}
}

func TestIntegrationCategorySlugConflicts(t *testing.T) {
	ctx, _, repo := newRepo(t)
	first := mustCategory(t, repo, "First", "first", nil)
	second := mustCategory(t, repo, "Second", "second", nil)

	if _, err := repo.CreateCategory(ctx, taxonomy.Category{Name: "Again", Slug: "first"}); !errors.Is(err, taxonomy.ErrCategorySlugTaken) {
		t.Fatalf("create duplicate: %v", err)
	}
	if _, err := repo.CreateCategory(ctx, taxonomy.Category{Name: "Again", Slug: "first", ParentID: &first.ID}); !errors.Is(err, taxonomy.ErrCategorySlugTaken) {
		t.Fatalf("create duplicate under a parent: %v", err)
	}
	// A failed create leaves nothing behind.
	if _, total, err := repo.ListCategories(ctx, 10, 0); err != nil || total != 2 {
		t.Fatalf("total after conflicts = %d, %v", total, err)
	}

	before, err := repo.CategoryByID(ctx, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.UpdateCategory(ctx, second.ID, taxonomy.CategoryUpdate{Name: str("Changed"), Slug: str("first")}); !errors.Is(err, taxonomy.ErrCategorySlugTaken) {
		t.Fatalf("update to another slug: %v", err)
	}
	if _, err := repo.UpdateCategory(ctx, second.ID, taxonomy.CategoryUpdate{Slug: str("first"), Parent: taxonomy.ParentChange{Set: true, ID: &first.ID}}); !errors.Is(err, taxonomy.ErrCategorySlugTaken) {
		t.Fatalf("update to another slug with a parent: %v", err)
	}
	after, err := repo.CategoryByID(ctx, second.ID)
	if err != nil || after.Name != before.Name || after.Slug != before.Slug || after.ParentID != nil || !after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Fatalf("a failed update changed the row: %+v -> %+v (%v)", before, after, err)
	}

	// Writing the row's own slug is not a conflict.
	same, err := repo.UpdateCategory(ctx, second.ID, taxonomy.CategoryUpdate{Slug: str("second"), Name: str("Second!")})
	if err != nil || same.Slug != "second" || same.Name != "Second!" {
		t.Fatalf("own slug = %+v, %v", same, err)
	}
	if same, err = repo.UpdateCategory(ctx, second.ID, taxonomy.CategoryUpdate{Slug: str("second"), Parent: taxonomy.ParentChange{Set: true, ID: &first.ID}}); err != nil || same.ParentID == nil {
		t.Fatalf("own slug with a parent = %+v, %v", same, err)
	}
}

func TestIntegrationCategoryListOrderAndTotal(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	if items, total, err := repo.ListCategories(ctx, 10, 0); err != nil || items == nil || len(items) != 0 || total != 0 {
		t.Fatalf("empty list = %v, %d, %v", items, total, err)
	}
	if items, err := repo.AllCategories(ctx); err != nil || items == nil || len(items) != 0 {
		t.Fatalf("empty all = %v, %v", items, err)
	}

	// Byte order (collation C): digits, upper case, lower case, then non-ASCII.
	names := []string{"b", "é", "B", "10", "a", "Z", "2", "dup", "dup", "dup"}
	var created []taxonomy.Category
	for i, name := range names {
		created = append(created, mustCategory(t, repo, name, fmt.Sprintf("slug-%d", i), nil))
	}
	var dupIDs []string
	for _, c := range created {
		if c.Name == "dup" {
			dupIDs = append(dupIDs, c.ID)
		}
	}
	slices.Sort(dupIDs)
	// Equal sort_order (as legacy rows have) falls back to name order.
	exec(t, ctx, pool, `UPDATE categories SET sort_order = 0`)
	wantNames := []string{"10", "2", "B", "Z", "a", "b", "dup", "dup", "dup", "é"}

	all, err := repo.AllCategories(ctx)
	if err != nil || len(all) != len(names) {
		t.Fatalf("all = %d items, %v", len(all), err)
	}
	var gotNames, gotDup []string
	for _, c := range all {
		gotNames = append(gotNames, c.Name)
		if c.Name == "dup" {
			gotDup = append(gotDup, c.ID)
		}
	}
	if !slices.Equal(gotNames, wantNames) || !slices.Equal(gotDup, dupIDs) {
		t.Fatalf("order = %v (dup ids %v), want %v (dup ids %v)", gotNames, gotDup, wantNames, dupIDs)
	}

	var paged []string
	for _, tc := range []struct{ limit, offset, want int }{{4, 0, 4}, {4, 4, 4}, {4, 8, 2}, {4, 12, 0}, {4, 1000, 0}} {
		items, total, err := repo.ListCategories(ctx, tc.limit, tc.offset)
		if err != nil || total != len(names) || items == nil || len(items) != tc.want {
			t.Fatalf("page limit %d offset %d: %d items, total %d, %v", tc.limit, tc.offset, len(items), total, err)
		}
		paged = append(paged, categoryIDs(items)...)
	}
	if !slices.Equal(paged, categoryIDs(all)) {
		t.Fatalf("pages concatenated = %v, want %v", paged, categoryIDs(all))
	}
	// Total counts rows, not the page.
	if items, total, err := repo.ListCategories(ctx, 1, 0); err != nil || len(items) != 1 || total != len(names) {
		t.Fatalf("limit 1: %d items, total %d, %v", len(items), total, err)
	}
}

func TestIntegrationCategoryHierarchyRules(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	a := mustCategory(t, repo, "A", "a", nil)
	b := mustCategory(t, repo, "B", "b", nil)

	toParent := func(id, parent string) (taxonomy.Category, error) {
		return repo.UpdateCategory(ctx, id, taxonomy.CategoryUpdate{Parent: taxonomy.ParentChange{Set: true, ID: &parent}})
	}
	snapshot := func() string { return tableText(t, ctx, pool, "categories") }

	// Direct cycle: A under B, then B under A.
	if _, err := toParent(a.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	before := snapshot()
	if _, err := toParent(b.ID, a.ID); !errors.Is(err, taxonomy.ErrCycle) {
		t.Fatalf("B under A: %v", err)
	}
	if snapshot() != before {
		t.Fatal("a rejected cycle changed data")
	}
	// A category cannot be its own parent, in any spelling of the id.
	for _, id := range []string{a.ID, strings.ToUpper(a.ID)} {
		if _, err := toParent(a.ID, id); !errors.Is(err, taxonomy.ErrCycle) {
			t.Fatalf("A under itself (%s): %v", id, err)
		}
	}

	// Indirect cycle over several levels: B > A (above), C under A, D under C;
	// moving B under D closes the loop.
	c := mustCategory(t, repo, "C", "c", &a.ID)
	d := mustCategory(t, repo, "D", "d", &c.ID)
	before = snapshot()
	for _, id := range []string{c.ID, d.ID} {
		if _, err := toParent(b.ID, id); !errors.Is(err, taxonomy.ErrCycle) {
			t.Fatalf("B under %s: %v", id, err)
		}
	}
	if snapshot() != before {
		t.Fatal("a rejected cycle changed data")
	}
	// A move that is not a cycle still works: D to the root level of another branch.
	e := mustCategory(t, repo, "E", "e", nil)
	if moved, err := toParent(d.ID, e.ID); err != nil || moved.ParentID == nil || *moved.ParentID != e.ID {
		t.Fatalf("D under E = %+v, %v", moved, err)
	}
	// Moving a node with descendants under a non-descendant keeps its subtree.
	if _, err := toParent(b.ID, e.ID); err != nil {
		t.Fatalf("B under E: %v", err)
	}
	if got, _ := repo.CategoryByID(ctx, a.ID); got.ParentID == nil || *got.ParentID != b.ID {
		t.Fatalf("A lost its parent B: %+v", got)
	}
	// And now E under any of its descendants is a cycle.
	for _, id := range []string{b.ID, a.ID, c.ID, d.ID} {
		if _, err := toParent(e.ID, id); !errors.Is(err, taxonomy.ErrCycle) {
			t.Fatalf("E under descendant %s: %v", id, err)
		}
	}
	// Setting NULL needs no check.
	if rooted, err := repo.UpdateCategory(ctx, b.ID, taxonomy.CategoryUpdate{Parent: taxonomy.ParentChange{Set: true}}); err != nil || rooted.ParentID != nil {
		t.Fatalf("B to root = %+v, %v", rooted, err)
	}
	requireNoCycle(t, repo)

	// Parent that does not exist.
	before = snapshot()
	if _, err := toParent(a.ID, missingID); !errors.Is(err, taxonomy.ErrParentNotFound) {
		t.Fatalf("update with missing parent: %v", err)
	}
	if _, err := repo.CreateCategory(ctx, taxonomy.Category{Name: "Orphan", Slug: "orphan", ParentID: str(missingID)}); !errors.Is(err, taxonomy.ErrParentNotFound) {
		t.Fatalf("create with missing parent: %v", err)
	}
	if snapshot() != before {
		t.Fatal("a missing parent changed data")
	}

	// A category with children cannot be deleted; nothing is deleted.
	if err := repo.DeleteCategory(ctx, e.ID); !errors.Is(err, taxonomy.ErrCategoryHasChildren) {
		t.Fatalf("delete E with children: %v", err)
	}
	if err := repo.DeleteCategory(ctx, a.ID); !errors.Is(err, taxonomy.ErrCategoryHasChildren) {
		t.Fatalf("delete A with children: %v", err)
	}
	if snapshot() != before {
		t.Fatal("a refused delete changed data")
	}
	// Once the children are gone the parent can go.
	if err := repo.DeleteCategory(ctx, d.ID); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteCategory(ctx, e.ID); err != nil {
		t.Fatalf("delete E after its last child is gone: %v", err)
	}
	// B is a root again and A is still its child, so B cannot go under A.
	if _, err := toParent(b.ID, a.ID); !errors.Is(err, taxonomy.ErrCycle) {
		t.Fatalf("B under its own child A: %v", err)
	}
}

// requireNoCycle walks every parent chain and fails when one never ends.
func requireNoCycle(t *testing.T, repo *Repository) {
	t.Helper()
	all, err := repo.AllCategories(t.Context())
	if err != nil {
		t.Fatalf("read categories: %v", err)
	}
	parent := map[string]string{}
	for _, c := range all {
		if c.ParentID != nil {
			parent[c.ID] = *c.ParentID
		}
	}
	for id := range parent {
		current, steps := id, 0
		for {
			next, ok := parent[current]
			if !ok {
				break
			}
			if steps++; steps > len(all) {
				t.Fatalf("category %s is part of a cycle", id)
			}
			current = next
		}
	}
}

func TestIntegrationTagCRUD(t *testing.T) {
	ctx, _, repo := newRepo(t)
	if items, total, err := repo.ListTags(ctx, 10, 0); err != nil || items == nil || len(items) != 0 || total != 0 {
		t.Fatalf("empty list = %v, %d, %v", items, total, err)
	}

	tag := mustTag(t, repo, " Go ", "go")
	if len(tag.ID) != 36 || tag.Name != " Go " || tag.Slug != "go" {
		t.Fatalf("tag = %+v", tag)
	}
	requireUTC(t, tag.CreatedAt, tag.UpdatedAt)
	got, err := repo.TagByID(ctx, strings.ToUpper(tag.ID))
	if err != nil || got != tag {
		t.Fatalf("get = %+v, %v (want %+v)", got, err, tag)
	}
	if _, err := repo.TagByID(ctx, missingID); !errors.Is(err, taxonomy.ErrTagNotFound) {
		t.Fatalf("missing id: %v", err)
	}

	renamed, err := repo.UpdateTag(ctx, tag.ID, taxonomy.TagUpdate{Name: str("Golang")})
	if err != nil || renamed.Name != "Golang" || renamed.Slug != "go" || !renamed.UpdatedAt.After(tag.UpdatedAt) || !renamed.CreatedAt.Equal(tag.CreatedAt) {
		t.Fatalf("rename = %+v, %v", renamed, err)
	}
	reslugged, err := repo.UpdateTag(ctx, tag.ID, taxonomy.TagUpdate{Slug: str("golang")})
	if err != nil || reslugged.Slug != "golang" || reslugged.Name != "Golang" {
		t.Fatalf("reslug = %+v, %v", reslugged, err)
	}
	both, err := repo.UpdateTag(ctx, tag.ID, taxonomy.TagUpdate{Name: str("Go!"), Slug: str("go")})
	if err != nil || both.Name != "Go!" || both.Slug != "go" {
		t.Fatalf("both = %+v, %v", both, err)
	}
	if _, err := repo.UpdateTag(ctx, missingID, taxonomy.TagUpdate{Name: str("x")}); !errors.Is(err, taxonomy.ErrTagNotFound) {
		t.Fatalf("update missing: %v", err)
	}

	other := mustTag(t, repo, "Other", "other")
	if _, err := repo.CreateTag(ctx, taxonomy.Tag{Name: "Again", Slug: "go"}); !errors.Is(err, taxonomy.ErrTagSlugTaken) {
		t.Fatalf("create duplicate: %v", err)
	}
	if _, err := repo.UpdateTag(ctx, other.ID, taxonomy.TagUpdate{Slug: str("go")}); !errors.Is(err, taxonomy.ErrTagSlugTaken) {
		t.Fatalf("update duplicate: %v", err)
	}
	if same, err := repo.UpdateTag(ctx, other.ID, taxonomy.TagUpdate{Slug: str("other")}); err != nil || same.Slug != "other" {
		t.Fatalf("own slug = %+v, %v", same, err)
	}
	if got, err := repo.TagByID(ctx, other.ID); err != nil || got.Name != "Other" {
		t.Fatalf("after failed update = %+v, %v", got, err)
	}
	// The same slug is fine in the other namespace.
	if _, err := repo.CreateCategory(ctx, taxonomy.Category{Name: "Go", Slug: "go"}); err != nil {
		t.Fatalf("category with a tag slug: %v", err)
	}

	if err := repo.DeleteTag(ctx, tag.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.TagByID(ctx, tag.ID); !errors.Is(err, taxonomy.ErrTagNotFound) {
		t.Fatalf("deleted tag: %v", err)
	}
	if err := repo.DeleteTag(ctx, tag.ID); !errors.Is(err, taxonomy.ErrTagNotFound) {
		t.Fatalf("second delete: %v", err)
	}
}

func TestIntegrationTagListOrderAndTotal(t *testing.T) {
	ctx, _, repo := newRepo(t)
	names := []string{"b", "é", "B", "10", "a", "Z", "2", "dup", "dup", "dup"}
	var dupIDs []string
	for i, name := range names {
		tag := mustTag(t, repo, name, fmt.Sprintf("slug-%d", i))
		if name == "dup" {
			dupIDs = append(dupIDs, tag.ID)
		}
	}
	slices.Sort(dupIDs)
	wantNames := []string{"10", "2", "B", "Z", "a", "b", "dup", "dup", "dup", "é"}

	var gotNames, gotDup, paged []string
	for _, tc := range []struct{ limit, offset, want int }{{4, 0, 4}, {4, 4, 4}, {4, 8, 2}, {4, 12, 0}, {4, 1000, 0}} {
		items, total, err := repo.ListTags(ctx, tc.limit, tc.offset)
		if err != nil || total != len(names) || items == nil || len(items) != tc.want {
			t.Fatalf("page limit %d offset %d: %d items, total %d, %v", tc.limit, tc.offset, len(items), total, err)
		}
		for _, tag := range items {
			gotNames = append(gotNames, tag.Name)
			if tag.Name == "dup" {
				gotDup = append(gotDup, tag.ID)
			}
		}
		paged = append(paged, tagIDs(items)...)
	}
	if !slices.Equal(gotNames, wantNames) || !slices.Equal(gotDup, dupIDs) || len(paged) != len(names) {
		t.Fatalf("order = %v (dup ids %v), want %v (dup ids %v)", gotNames, gotDup, wantNames, dupIDs)
	}
}

func TestIntegrationReplaceAndReadCategoryLinks(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	content := insertContent(t, ctx, pool, "post")
	bystander := insertContent(t, ctx, pool, "bystander")
	// Two categories with the same name prove the id tiebreak.
	x := mustCategory(t, repo, "b", "x", nil)
	y := mustCategory(t, repo, "a", "y", nil)
	z := mustCategory(t, repo, "a", "z", &y.ID)
	last := mustCategory(t, repo, "B", "upper", nil)
	byName := func(ids ...taxonomy.Category) []string {
		slices.SortFunc(ids, func(l, r taxonomy.Category) int {
			if c := strings.Compare(l.Name, r.Name); c != 0 {
				return c
			}
			return strings.Compare(l.ID, r.ID)
		})
		return categoryIDs(ids)
	}

	if got, err := repo.CategoriesOfContent(ctx, content); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("no links yet = %v, %v", got, err)
	}
	if _, err := repo.ReplaceContentCategories(ctx, bystander, []string{x.ID}); err != nil {
		t.Fatal(err)
	}

	// Add.
	got, err := repo.ReplaceContentCategories(ctx, content, []string{x.ID, z.ID, y.ID})
	if err != nil || !slices.Equal(categoryIDs(got), byName(x, y, z)) {
		t.Fatalf("add = %v, %v (want %v)", categoryIDs(got), err, byName(x, y, z))
	}
	if got[len(got)-1].ID != x.ID || got[0].Name != "a" || got[2].Name != "b" {
		t.Fatalf("not ordered by name: %+v", got)
	}
	if z.ParentID == nil {
		t.Fatal("setup: z must have a parent")
	}
	for _, c := range got {
		if c.ID == z.ID && (c.ParentID == nil || *c.ParentID != y.ID) {
			t.Fatalf("link result lost the parent: %+v", c)
		}
	}
	read, err := repo.CategoriesOfContent(ctx, strings.ToUpper(content))
	if err != nil || !slices.Equal(categoryIDs(read), categoryIDs(got)) {
		t.Fatalf("read = %v, %v", categoryIDs(read), err)
	}
	requireUTC(t, got[0].CreatedAt, got[0].UpdatedAt)

	// Replace: add one, keep one, drop two.
	got, err = repo.ReplaceContentCategories(ctx, content, []string{strings.ToUpper(x.ID), last.ID})
	if err != nil || !slices.Equal(categoryIDs(got), byName(x, last)) {
		t.Fatalf("replace = %v, %v (want %v)", categoryIDs(got), err, byName(x, last))
	}
	if n := queryInt(t, ctx, pool, `SELECT count(*) FROM content_categories WHERE content_id = $1::uuid`, content); n != 2 {
		t.Fatalf("link rows = %d, want 2", n)
	}
	// Same list again is a no-op.
	if again, err := repo.ReplaceContentCategories(ctx, content, []string{x.ID, last.ID}); err != nil || !slices.Equal(categoryIDs(again), categoryIDs(got)) {
		t.Fatalf("idempotent replace = %v, %v", categoryIDs(again), err)
	}

	// A missing id fails and keeps the old links.
	for _, ids := range [][]string{{missingID}, {x.ID, missingID}, {missingID, y.ID, last.ID}} {
		if _, err := repo.ReplaceContentCategories(ctx, content, ids); !errors.Is(err, taxonomy.ErrCategoryRefNotFound) {
			t.Fatalf("replace with %v: %v", ids, err)
		}
		if kept, err := repo.CategoriesOfContent(ctx, content); err != nil || !slices.Equal(categoryIDs(kept), byName(x, last)) {
			t.Fatalf("links after a failed replace = %v, %v", categoryIDs(kept), err)
		}
	}

	// Empty list (nil too) removes every link.
	if cleared, err := repo.ReplaceContentCategories(ctx, content, []string{}); err != nil || cleared == nil || len(cleared) != 0 {
		t.Fatalf("clear = %v, %v", cleared, err)
	}
	if _, err := repo.ReplaceContentCategories(ctx, content, []string{x.ID}); err != nil {
		t.Fatal(err)
	}
	if cleared, err := repo.ReplaceContentCategories(ctx, content, nil); err != nil || cleared == nil || len(cleared) != 0 {
		t.Fatalf("clear with nil = %v, %v", cleared, err)
	}
	if n := queryInt(t, ctx, pool, `SELECT count(*) FROM content_categories WHERE content_id = $1::uuid`, content); n != 0 {
		t.Fatalf("link rows after clear = %d", n)
	}
	// Another content's links are never touched.
	if other, err := repo.CategoriesOfContent(ctx, bystander); err != nil || !slices.Equal(categoryIDs(other), []string{x.ID}) {
		t.Fatalf("bystander links = %v, %v", categoryIDs(other), err)
	}

	// Content that does not exist or is soft-deleted wins over a bad id list.
	if _, err := repo.ReplaceContentCategories(ctx, content, []string{x.ID}); err != nil {
		t.Fatal(err)
	}
	softDeleteContent(t, ctx, pool, content)
	deletedRow := tableText(t, ctx, pool, "contents")
	for name, id := range map[string]string{"missing": missingID, "soft-deleted": content} {
		if _, err := repo.CategoriesOfContent(ctx, id); !errors.Is(err, taxonomy.ErrContentNotFound) {
			t.Fatalf("read %s content: %v", name, err)
		}
		for _, ids := range [][]string{{}, {y.ID}, {missingID}, {y.ID, missingID}} {
			if _, err := repo.ReplaceContentCategories(ctx, id, ids); !errors.Is(err, taxonomy.ErrContentNotFound) {
				t.Fatalf("replace %s content with %v: %v", name, ids, err)
			}
		}
	}
	if n := queryInt(t, ctx, pool, `SELECT count(*) FROM content_categories WHERE content_id = $1::uuid`, content); n != 1 {
		t.Fatalf("links of the soft-deleted content = %d, want the 1 it had", n)
	}
	if got := tableText(t, ctx, pool, "contents"); got != deletedRow {
		t.Fatal("a failed replace changed contents")
	}
}

func TestIntegrationReplaceAndReadTagLinks(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	content := insertContent(t, ctx, pool, "post")
	bystander := insertContent(t, ctx, pool, "bystander")
	x := mustTag(t, repo, "b", "x")
	y := mustTag(t, repo, "a", "y")
	z := mustTag(t, repo, "a", "z")
	last := mustTag(t, repo, "B", "upper")
	byName := func(ids ...taxonomy.Tag) []string {
		slices.SortFunc(ids, func(l, r taxonomy.Tag) int {
			if c := strings.Compare(l.Name, r.Name); c != 0 {
				return c
			}
			return strings.Compare(l.ID, r.ID)
		})
		return tagIDs(ids)
	}
	if got, err := repo.TagsOfContent(ctx, content); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("no links yet = %v, %v", got, err)
	}
	if _, err := repo.ReplaceContentTags(ctx, bystander, []string{x.ID}); err != nil {
		t.Fatal(err)
	}
	// The category links of the same content are independent.
	category := mustCategory(t, repo, "Cat", "cat", nil)
	if _, err := repo.ReplaceContentCategories(ctx, content, []string{category.ID}); err != nil {
		t.Fatal(err)
	}

	got, err := repo.ReplaceContentTags(ctx, content, []string{x.ID, z.ID, y.ID})
	if err != nil || !slices.Equal(tagIDs(got), byName(x, y, z)) || got[0].Name != "a" || got[2].Name != "b" {
		t.Fatalf("add = %v, %v (want %v)", tagIDs(got), err, byName(x, y, z))
	}
	if read, err := repo.TagsOfContent(ctx, strings.ToUpper(content)); err != nil || !slices.Equal(tagIDs(read), tagIDs(got)) {
		t.Fatalf("read = %v, %v", tagIDs(read), err)
	}
	got, err = repo.ReplaceContentTags(ctx, content, []string{x.ID, last.ID})
	if err != nil || !slices.Equal(tagIDs(got), byName(x, last)) {
		t.Fatalf("replace = %v, %v", tagIDs(got), err)
	}
	for _, ids := range [][]string{{missingID}, {x.ID, missingID}} {
		if _, err := repo.ReplaceContentTags(ctx, content, ids); !errors.Is(err, taxonomy.ErrTagRefNotFound) {
			t.Fatalf("replace with %v: %v", ids, err)
		}
		if kept, err := repo.TagsOfContent(ctx, content); err != nil || !slices.Equal(tagIDs(kept), byName(x, last)) {
			t.Fatalf("links after a failed replace = %v, %v", tagIDs(kept), err)
		}
	}
	// A category id is not a tag id.
	if _, err := repo.ReplaceContentTags(ctx, content, []string{category.ID}); !errors.Is(err, taxonomy.ErrTagRefNotFound) {
		t.Fatalf("category id as tag: %v", err)
	}
	if cleared, err := repo.ReplaceContentTags(ctx, content, []string{}); err != nil || cleared == nil || len(cleared) != 0 {
		t.Fatalf("clear = %v, %v", cleared, err)
	}
	if other, err := repo.TagsOfContent(ctx, bystander); err != nil || !slices.Equal(tagIDs(other), []string{x.ID}) {
		t.Fatalf("bystander links = %v, %v", tagIDs(other), err)
	}
	if cats, err := repo.CategoriesOfContent(ctx, content); err != nil || !slices.Equal(categoryIDs(cats), []string{category.ID}) {
		t.Fatalf("category links changed: %v, %v", categoryIDs(cats), err)
	}

	softDeleteContent(t, ctx, pool, content)
	for name, id := range map[string]string{"missing": missingID, "soft-deleted": content} {
		if _, err := repo.TagsOfContent(ctx, id); !errors.Is(err, taxonomy.ErrContentNotFound) {
			t.Fatalf("read %s content: %v", name, err)
		}
		for _, ids := range [][]string{{}, {y.ID}, {missingID}, {y.ID, missingID}} {
			if _, err := repo.ReplaceContentTags(ctx, id, ids); !errors.Is(err, taxonomy.ErrContentNotFound) {
				t.Fatalf("replace %s content with %v: %v", name, ids, err)
			}
		}
	}
}

// TestIntegrationReplaceLinksNeverWritesContents compares the whole contents
// table, updated_at included, before and after every kind of replace.
func TestIntegrationReplaceLinksNeverWritesContents(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	content := insertContent(t, ctx, pool, "post")
	insertContent(t, ctx, pool, "other")
	category := mustCategory(t, repo, "Cat", "cat", nil)
	tag := mustTag(t, repo, "Tag", "tag")
	before := tableText(t, ctx, pool, "contents")
	updatedAt := queryString(t, ctx, pool, `SELECT updated_at::text FROM contents WHERE id = $1::uuid`, content)

	for _, ids := range [][]string{{category.ID}, {}, {category.ID}} {
		if _, err := repo.ReplaceContentCategories(ctx, content, ids); err != nil {
			t.Fatal(err)
		}
	}
	for _, ids := range [][]string{{tag.ID}, {}, {tag.ID}} {
		if _, err := repo.ReplaceContentTags(ctx, content, ids); err != nil {
			t.Fatal(err)
		}
	}
	_, _ = repo.ReplaceContentCategories(ctx, content, []string{missingID})
	_, _ = repo.ReplaceContentTags(ctx, content, []string{missingID})
	if _, err := repo.CategoriesOfContent(ctx, content); err != nil {
		t.Fatal(err)
	}
	if got := tableText(t, ctx, pool, "contents"); got != before {
		t.Fatal("contents changed")
	}
	if got := queryString(t, ctx, pool, `SELECT updated_at::text FROM contents WHERE id = $1::uuid`, content); got != updatedAt {
		t.Fatalf("contents.updated_at = %s, want %s", got, updatedAt)
	}
}

// TestIntegrationDeleteAttachedCategoryAndTag: deleting a category or tag that
// is attached to content removes only its link rows.
func TestIntegrationDeleteAttachedCategoryAndTag(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	content := insertContent(t, ctx, pool, "post")
	second := insertContent(t, ctx, pool, "second")
	keepCategory := mustCategory(t, repo, "Keep", "keep", nil)
	dropCategory := mustCategory(t, repo, "Drop", "drop", nil)
	keepTag := mustTag(t, repo, "Keep", "keep")
	dropTag := mustTag(t, repo, "Drop", "drop")
	for _, id := range []string{content, second} {
		if _, err := repo.ReplaceContentCategories(ctx, id, []string{keepCategory.ID, dropCategory.ID}); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.ReplaceContentTags(ctx, id, []string{keepTag.ID, dropTag.ID}); err != nil {
			t.Fatal(err)
		}
	}
	contents := tableText(t, ctx, pool, "contents")

	if err := repo.DeleteCategory(ctx, dropCategory.ID); err != nil {
		t.Fatalf("delete attached category: %v", err)
	}
	if err := repo.DeleteTag(ctx, dropTag.ID); err != nil {
		t.Fatalf("delete attached tag: %v", err)
	}
	if got := tableText(t, ctx, pool, "contents"); got != contents {
		t.Fatal("deleting a category or tag changed contents")
	}
	if n := queryInt(t, ctx, pool, `SELECT count(*) FROM contents`); n != 2 {
		t.Fatalf("contents rows = %d, want 2", n)
	}
	for _, id := range []string{content, second} {
		cats, err := repo.CategoriesOfContent(ctx, id)
		if err != nil || !slices.Equal(categoryIDs(cats), []string{keepCategory.ID}) {
			t.Fatalf("categories of %s = %v, %v", id, categoryIDs(cats), err)
		}
		tags, err := repo.TagsOfContent(ctx, id)
		if err != nil || !slices.Equal(tagIDs(tags), []string{keepTag.ID}) {
			t.Fatalf("tags of %s = %v, %v", id, tagIDs(tags), err)
		}
	}
	if n := queryInt(t, ctx, pool, `SELECT (SELECT count(*) FROM content_categories) + (SELECT count(*) FROM content_tags)`); n != 4 {
		t.Fatalf("link rows = %d, want 4", n)
	}
}

// TestIntegrationHardDeletingContentCascadesLinks: removing a content row
// removes its links and nothing else.
func TestIntegrationHardDeletingContentCascadesLinks(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	content := insertContent(t, ctx, pool, "post")
	category := mustCategory(t, repo, "Cat", "cat", nil)
	tag := mustTag(t, repo, "Tag", "tag")
	if _, err := repo.ReplaceContentCategories(ctx, content, []string{category.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ReplaceContentTags(ctx, content, []string{tag.ID}); err != nil {
		t.Fatal(err)
	}
	exec(t, ctx, pool, `DELETE FROM contents WHERE id = $1::uuid`, content)
	if n := queryInt(t, ctx, pool, `SELECT (SELECT count(*) FROM content_categories) + (SELECT count(*) FROM content_tags)`); n != 0 {
		t.Fatalf("links after the content row was deleted = %d", n)
	}
	if _, err := repo.CategoryByID(ctx, category.ID); err != nil {
		t.Fatalf("category removed with its content: %v", err)
	}
	if _, err := repo.TagByID(ctx, tag.ID); err != nil {
		t.Fatalf("tag removed with its content: %v", err)
	}
}

func levelNames(t *testing.T, repo *Repository, parent *string) []string {
	t.Helper()
	all, err := repo.AllCategories(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range all {
		if (c.ParentID == nil) == (parent == nil) && (parent == nil || *c.ParentID == *parent) {
			names = append(names, c.Name)
		}
	}
	return names
}

func TestIntegrationSortOrderDefaultsAndLegacyRows(t *testing.T) {
	ctx, pool := newBase(t)
	exec(t, ctx, pool, migrationSQL(t, taxonomyMigration, "up"))
	// Rows that exist before the sort_order migration.
	exec(t, ctx, pool, `INSERT INTO categories (name, slug) VALUES ('b', 'b'), ('a', 'a'), ('c', 'c')`)
	exec(t, ctx, pool, migrationSQL(t, sortOrderMigr, "up"))
	repo := New(pool)

	if got := levelNames(t, repo, nil); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Fatalf("legacy order = %v, want name order", got)
	}
	if n := queryInt(t, ctx, pool, `SELECT count(*) FROM categories WHERE sort_order = 0`); n != 3 {
		t.Fatalf("legacy rows with sort_order 0 = %d", n)
	}
	// A new category goes to the end of its level, even with a name that sorts first.
	first := mustCategory(t, repo, "0-new", "new", nil)
	if first.SortOrder != 1 {
		t.Fatalf("new sort_order = %d, want 1", first.SortOrder)
	}
	if got := levelNames(t, repo, nil); !slices.Equal(got, []string{"a", "b", "c", "0-new"}) {
		t.Fatalf("order = %v", got)
	}
	// The first child of a parent starts at 0 and the next one follows it.
	parent := mustCategory(t, repo, "P", "p", nil).ID
	if c := mustCategory(t, repo, "z", "kid-z", &parent); c.SortOrder != 0 {
		t.Fatalf("first child sort_order = %d", c.SortOrder)
	}
	if c := mustCategory(t, repo, "a", "kid-a", &parent); c.SortOrder != 1 {
		t.Fatalf("second child sort_order = %d", c.SortOrder)
	}
	if got := levelNames(t, repo, &parent); !slices.Equal(got, []string{"z", "a"}) {
		t.Fatalf("children = %v", got)
	}
}

func TestIntegrationMoveCategory(t *testing.T) {
	ctx, _, repo := newRepo(t)
	a := mustCategory(t, repo, "a", "a", nil)
	b := mustCategory(t, repo, "b", "b", nil)
	c := mustCategory(t, repo, "c", "c", nil)
	kid := mustCategory(t, repo, "kid", "kid", &a.ID)
	other := mustCategory(t, repo, "other-kid", "other-kid", &b.ID)

	move := func(id string, dir taxonomy.MoveDirection) taxonomy.Category {
		t.Helper()
		got, err := repo.MoveCategory(ctx, id, dir)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	move(b.ID, taxonomy.MoveUp)
	if got := levelNames(t, repo, nil); !slices.Equal(got, []string{"b", "a", "c"}) {
		t.Fatalf("after b up = %v", got)
	}
	move(b.ID, taxonomy.MoveUp) // already first: no change
	move(c.ID, taxonomy.MoveDown)
	if got := levelNames(t, repo, nil); !slices.Equal(got, []string{"b", "a", "c"}) {
		t.Fatalf("edges changed the order: %v", got)
	}
	move(a.ID, taxonomy.MoveDown)
	if got := levelNames(t, repo, nil); !slices.Equal(got, []string{"b", "c", "a"}) {
		t.Fatalf("after a down = %v", got)
	}
	// Children follow the parent and other levels are untouched.
	if got := levelNames(t, repo, &a.ID); !slices.Equal(got, []string{"kid"}) {
		t.Fatalf("kid level = %v", got)
	}
	if got, _ := repo.CategoryByID(ctx, other.ID); got.SortOrder != 0 || got.ParentID == nil || *got.ParentID != b.ID {
		t.Fatalf("other level changed: %+v", got)
	}
	if got, _ := repo.CategoryByID(ctx, kid.ID); got.UpdatedAt.After(kid.UpdatedAt) {
		t.Fatal("a move touched updated_at of another level")
	}
	if _, err := repo.MoveCategory(ctx, "00000000-0000-4000-8000-0000000000ff", taxonomy.MoveUp); !errors.Is(err, taxonomy.ErrCategoryNotFound) {
		t.Fatalf("unknown id err = %v", err)
	}
}

func TestIntegrationReparentGoesToEndOfNewLevel(t *testing.T) {
	ctx, _, repo := newRepo(t)
	a := mustCategory(t, repo, "a", "a", nil)
	mustCategory(t, repo, "b", "b", nil)
	x := mustCategory(t, repo, "x", "x", &a.ID)
	mustCategory(t, repo, "y", "y", &a.ID)
	mid := mustCategory(t, repo, "0-mid", "mid", nil) // at the end of the roots

	if _, err := repo.UpdateCategory(ctx, x.ID, taxonomy.CategoryUpdate{Parent: taxonomy.ParentChange{Set: true}}); err != nil {
		t.Fatal(err)
	}
	if got := levelNames(t, repo, nil); !slices.Equal(got, []string{"a", "b", "0-mid", "x"}) {
		t.Fatalf("roots after reparent to root = %v", got)
	}
	// Setting the same parent keeps the position.
	if _, err := repo.UpdateCategory(ctx, mid.ID, taxonomy.CategoryUpdate{Parent: taxonomy.ParentChange{Set: true}}); err != nil {
		t.Fatal(err)
	}
	if got := levelNames(t, repo, nil); !slices.Equal(got, []string{"a", "b", "0-mid", "x"}) {
		t.Fatalf("same parent changed the order: %v", got)
	}
	// Moving under a parent with children appends to that level.
	if _, err := repo.UpdateCategory(ctx, mid.ID, taxonomy.CategoryUpdate{Parent: taxonomy.ParentChange{Set: true, ID: &a.ID}}); err != nil {
		t.Fatal(err)
	}
	if got := levelNames(t, repo, &a.ID); !slices.Equal(got, []string{"y", "0-mid"}) {
		t.Fatalf("children of a = %v", got)
	}
	// Deleting a sibling keeps the relative order of the rest.
	if err := repo.DeleteCategory(ctx, x.ID); err != nil {
		t.Fatal(err)
	}
	if got := levelNames(t, repo, nil); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("roots after delete = %v", got)
	}
}
