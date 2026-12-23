package taxonomy

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"golang-core/backend/internal/shared/apperror"
)

const (
	unknownID = "99999999-9999-4999-8999-999999999999"
	upperID   = "ABCDEF12-3456-4789-8ABC-DEF012345678"
)

var baseTime = time.Date(2026, 11, 14, 19, 47, 51, 0, time.UTC)

// memoryRepo is an in-memory Repository for the category methods. The embedded
// nil interface makes any tag or content-link call panic.
type memoryRepo struct {
	Repository
	cats    []Category
	writes  int // Create, Update and Delete calls
	reads   int // every other category call
	err     error
	created Category
	updated CategoryUpdate
	moved   MoveDirection
	tick    int
}

func (r *memoryRepo) seed(id, name, slug string, parent *string) {
	r.cats = append(r.cats, Category{ID: id, Name: name, Slug: slug, ParentID: parent, CreatedAt: baseTime, UpdatedAt: baseTime})
}

func (r *memoryRepo) find(id string) int {
	for i, c := range r.cats {
		if c.ID == id {
			return i
		}
	}
	return -1
}

func (r *memoryRepo) CreateCategory(_ context.Context, c Category) (Category, error) {
	r.writes++
	r.created = c
	if r.err != nil {
		return Category{}, r.err
	}
	for _, other := range r.cats {
		if other.Slug == c.Slug {
			return Category{}, ErrCategorySlugTaken
		}
	}
	if c.ParentID != nil && r.find(*c.ParentID) < 0 {
		return Category{}, ErrParentNotFound
	}
	c.ID = fmt.Sprintf("00000000-0000-4000-8000-%012d", len(r.cats)+1)
	c.CreatedAt, c.UpdatedAt = baseTime, baseTime
	r.cats = append(r.cats, c)
	return c, nil
}

func (r *memoryRepo) CategoryByID(_ context.Context, id string) (Category, error) {
	r.reads++
	if r.err != nil {
		return Category{}, r.err
	}
	if i := r.find(id); i >= 0 {
		return r.cats[i], nil
	}
	return Category{}, ErrCategoryNotFound
}

func (r *memoryRepo) sorted() []Category {
	out := append([]Category{}, r.cats...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name // byte order, like collation C
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (r *memoryRepo) ListCategories(_ context.Context, limit, offset int) ([]Category, int, error) {
	r.reads++
	if r.err != nil {
		return nil, 0, r.err
	}
	all := r.sorted()
	start := min(offset, len(all))
	return all[start:min(start+limit, len(all))], len(all), nil
}

func (r *memoryRepo) AllCategories(context.Context) ([]Category, error) {
	r.reads++
	if r.err != nil {
		return nil, r.err
	}
	out := r.sorted()
	sort.SliceStable(out, func(i, j int) bool { return out[i].SortOrder < out[j].SortOrder })
	return out, nil
}

func (r *memoryRepo) MoveCategory(_ context.Context, id string, dir MoveDirection) (Category, error) {
	r.writes++
	r.moved = dir
	if r.err != nil {
		return Category{}, r.err
	}
	i := r.find(id)
	if i < 0 {
		return Category{}, ErrCategoryNotFound
	}
	return r.cats[i], nil
}

func (r *memoryRepo) UpdateCategory(_ context.Context, id string, u CategoryUpdate) (Category, error) {
	r.writes++
	r.updated = u
	if r.err != nil {
		return Category{}, r.err
	}
	i := r.find(id)
	if i < 0 {
		return Category{}, ErrCategoryNotFound
	}
	if u.Parent.Set && u.Parent.ID != nil {
		if r.find(*u.Parent.ID) < 0 {
			return Category{}, ErrParentNotFound
		}
		// The new parent must not be the category or one of its descendants.
		for cur := u.Parent.ID; cur != nil; cur = r.cats[r.find(*cur)].ParentID {
			if *cur == id {
				return Category{}, ErrCycle
			}
		}
	}
	if u.Slug != nil {
		for j, other := range r.cats {
			if j != i && other.Slug == *u.Slug {
				return Category{}, ErrCategorySlugTaken
			}
		}
	}
	c := r.cats[i]
	if u.Name != nil {
		c.Name = *u.Name
	}
	if u.Slug != nil {
		c.Slug = *u.Slug
	}
	if u.Parent.Set {
		c.ParentID = u.Parent.ID
	}
	r.tick++
	c.UpdatedAt = baseTime.Add(time.Duration(r.tick) * time.Minute)
	r.cats[i] = c
	return c, nil
}

func (r *memoryRepo) DeleteCategory(_ context.Context, id string) error {
	r.writes++
	if r.err != nil {
		return r.err
	}
	i := r.find(id)
	if i < 0 {
		return ErrCategoryNotFound
	}
	for _, c := range r.cats {
		if c.ParentID != nil && *c.ParentID == id {
			return ErrCategoryHasChildren
		}
	}
	r.cats = append(r.cats[:i], r.cats[i+1:]...)
	return nil
}

func ptr[T any](v T) *T { return &v }

// idN is the id of the Nth seeded category.
func idN(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

// threeLevels seeds Root(1) > Child(2) > Grandchild(3) and Other(4).
func threeLevels() *memoryRepo {
	r := &memoryRepo{}
	r.seed(idN(1), "Root", "root", nil)
	r.seed(idN(2), "Child", "child", ptr(idN(1)))
	r.seed(idN(3), "Grandchild", "grandchild", ptr(idN(2)))
	r.seed(idN(4), "Other", "other", nil)
	return r
}

// requireApp checks the error is an *apperror.Error of the kind and fields.
func requireApp(t *testing.T, err error, kind apperror.Kind, fields ...apperror.FieldError) *apperror.Error {
	t.Helper()
	var app *apperror.Error
	if !errors.As(err, &app) || app.Kind != kind {
		t.Fatalf("err=%v want kind %s", err, kind)
	}
	if len(fields) == 0 {
		fields = nil
	}
	if !reflect.DeepEqual(app.Fields, fields) {
		t.Fatalf("fields=%v want %v", app.Fields, fields)
	}
	return app
}

func field(name, code string) apperror.FieldError {
	return apperror.FieldError{Field: name, Code: code}
}

func TestCategoryCreateRootAndChild(t *testing.T) {
	r := &memoryRepo{}
	s := NewCategoryService(r)
	root, err := s.Create(context.Background(), CategoryInput{Name: "  Guides \t", Slug: "guides"})
	if err != nil {
		t.Fatal(err)
	}
	if root.Name != "Guides" || root.ParentID != nil || r.created.Name != "Guides" {
		t.Fatalf("root=%+v stored=%+v", root, r.created)
	}
	child, err := s.Create(context.Background(), CategoryInput{Name: "Go", Slug: "go", ParentID: ptr(strings.ToUpper(root.ID))})
	if err != nil {
		t.Fatal(err)
	}
	if child.ParentID == nil || *child.ParentID != root.ID {
		t.Fatalf("child parent=%v want %s", child.ParentID, root.ID)
	}
	// An upper case parent id reaches the repository in lower case.
	if got := *r.created.ParentID; got != root.ID {
		t.Fatalf("repository parent=%q", got)
	}
}

func TestCategoryCreateValidation(t *testing.T) {
	long := strings.Repeat("a", 256)
	for _, tc := range []struct {
		name string
		in   CategoryInput
		want []apperror.FieldError
	}{
		{"empty name", CategoryInput{Slug: "s"}, []apperror.FieldError{field("name", "required")}},
		{"blank name", CategoryInput{Name: " \t\n", Slug: "s"}, []apperror.FieldError{field("name", "required")}},
		{"name over 255 runes", CategoryInput{Name: strings.Repeat("é", 256), Slug: "s"}, []apperror.FieldError{field("name", "max")}},
		{"name NUL", CategoryInput{Name: "a\x00b", Slug: "s"}, []apperror.FieldError{field("name", "format")}},
		{"empty slug", CategoryInput{Name: "n"}, []apperror.FieldError{field("slug", "required")}},
		{"slug over 255", CategoryInput{Name: "n", Slug: long}, []apperror.FieldError{field("slug", "max")}},
		{"slug upper case", CategoryInput{Name: "n", Slug: "Upper"}, []apperror.FieldError{field("slug", "format")}},
		{"slug with space", CategoryInput{Name: "n", Slug: "a b"}, []apperror.FieldError{field("slug", "format")}},
		{"slug is not trimmed", CategoryInput{Name: "n", Slug: " a"}, []apperror.FieldError{field("slug", "format")}},
		{"slug underscore", CategoryInput{Name: "n", Slug: "a_b"}, []apperror.FieldError{field("slug", "format")}},
		{"parent not a uuid", CategoryInput{Name: "n", Slug: "s", ParentID: ptr("nope")}, []apperror.FieldError{field("parent_id", "uuid")}},
		{"empty parent", CategoryInput{Name: "n", Slug: "s", ParentID: ptr("")}, []apperror.FieldError{field("parent_id", "uuid")}},
		{"all three", CategoryInput{Name: "", Slug: "BAD", ParentID: ptr("x")}, []apperror.FieldError{field("name", "required"), field("slug", "format"), field("parent_id", "uuid")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &memoryRepo{}
			_, err := NewCategoryService(r).Create(context.Background(), tc.in)
			requireApp(t, err, apperror.Validation, tc.want...)
			if r.writes != 0 {
				t.Fatal("invalid input reached the repository")
			}
		})
	}
	// A name of exactly 255 runes and a slug of exactly 255 bytes are valid.
	if _, err := NewCategoryService(&memoryRepo{}).Create(context.Background(), CategoryInput{Name: strings.Repeat("é", 255), Slug: strings.Repeat("a", 255)}); err != nil {
		t.Fatal(err)
	}
}

func TestCategoryCreateRepositoryErrors(t *testing.T) {
	r := threeLevels()
	s := NewCategoryService(r)
	_, err := s.Create(context.Background(), CategoryInput{Name: "x", Slug: "root"})
	requireApp(t, err, apperror.Conflict)
	if !errors.Is(err, ErrCategorySlugTaken) {
		t.Fatalf("cause lost: %v", err)
	}
	_, err = s.Create(context.Background(), CategoryInput{Name: "x", Slug: "x", ParentID: ptr(unknownID)})
	requireApp(t, err, apperror.Validation, field("parent_id", "exists"))
	if len(r.cats) != 4 {
		t.Fatalf("categories=%d, rejected create stored something", len(r.cats))
	}
}

func TestCategoryGet(t *testing.T) {
	r := threeLevels()
	s := NewCategoryService(r)
	got, err := s.Get(context.Background(), strings.ToUpper(idN(2)))
	if err != nil || got.ID != idN(2) {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	_, err = s.Get(context.Background(), "nope")
	requireApp(t, err, apperror.Validation, field("id", "uuid"))
	_, err = s.Get(context.Background(), unknownID)
	requireApp(t, err, apperror.NotFound)
}

func TestCategoryListPagination(t *testing.T) {
	r := &memoryRepo{}
	for i, name := range []string{"b", "a", "c", "B", "a"} {
		r.seed(idN(5-i), name, fmt.Sprintf("s%d", i), nil)
	}
	s := NewCategoryService(r)
	page, err := s.List(context.Background(), 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	// Byte order: "B" < "a" < "b" < "c"; equal names order by id.
	var names []string
	for _, c := range page.Items {
		names = append(names, c.Name+c.ID[len(c.ID)-1:])
	}
	if !reflect.DeepEqual(names, []string{"B2", "a1"}) || page.Total != 5 || page.TotalPages != 3 || page.Page != 1 || page.PerPage != 2 {
		t.Fatalf("page=%+v names=%v", page, names)
	}
	last, _ := s.List(context.Background(), 3, 2)
	if len(last.Items) != 1 {
		t.Fatalf("last=%+v", last)
	}
	beyond, err := s.List(context.Background(), 9, 2)
	if err != nil || beyond.Items == nil || len(beyond.Items) != 0 || beyond.Total != 5 || beyond.TotalPages != 3 || beyond.Page != 9 {
		t.Fatalf("beyond=%+v err=%v", beyond, err)
	}
	empty, err := NewCategoryService(&memoryRepo{}).List(context.Background(), DefaultPage, DefaultPerPage)
	if err != nil || empty.Items == nil || empty.Total != 0 || empty.TotalPages != 0 {
		t.Fatalf("empty=%+v err=%v", empty, err)
	}
}

func TestCategoryListValidation(t *testing.T) {
	for _, tc := range []struct {
		name          string
		page, perPage int
		want          []apperror.FieldError
	}{
		{"page 0", 0, 20, []apperror.FieldError{field("page", "min")}},
		{"page negative", -1, 20, []apperror.FieldError{field("page", "min")}},
		{"page over max", MaxPage + 1, 20, []apperror.FieldError{field("page", "max")}},
		{"per_page 0", 1, 0, []apperror.FieldError{field("per_page", "min")}},
		{"per_page over max", 1, MaxPerPage + 1, []apperror.FieldError{field("per_page", "max")}},
		{"both", 0, 101, []apperror.FieldError{field("page", "min"), field("per_page", "max")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &memoryRepo{}
			_, err := NewCategoryService(r).List(context.Background(), tc.page, tc.perPage)
			requireApp(t, err, apperror.Validation, tc.want...)
			if r.reads != 0 {
				t.Fatal("invalid input reached the repository")
			}
		})
	}
	// The largest allowed page and per_page are accepted.
	if _, err := NewCategoryService(&memoryRepo{}).List(context.Background(), MaxPage, MaxPerPage); err != nil {
		t.Fatal(err)
	}
}

func TestCategoryTree(t *testing.T) {
	r := threeLevels()
	r.seed(idN(5), "Alpha", "alpha", ptr(idN(1)))
	r.seed(idN(6), "Child", "child-2", ptr(idN(1))) // same name as 2: id order
	roots, err := NewCategoryService(r).Tree(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(roots) != 2 || roots[0].Category.Name != "Other" || roots[1].Category.Name != "Root" {
		t.Fatalf("roots=%v", roots)
	}
	if roots[0].Children == nil || len(roots[0].Children) != 0 {
		t.Fatalf("leaf children=%#v want empty non-nil", roots[0].Children)
	}
	root := roots[1]
	var kids []string
	for _, k := range root.Children {
		kids = append(kids, k.Category.Name+k.Category.ID[len(k.Category.ID)-1:])
	}
	if !reflect.DeepEqual(kids, []string{"Alpha5", "Child2", "Child6"}) {
		t.Fatalf("children=%v", kids)
	}
	grand := root.Children[1].Children
	if len(grand) != 1 || grand[0].Category.ID != idN(3) || grand[0].Children == nil || len(grand[0].Children) != 0 {
		t.Fatalf("grandchildren=%+v", grand)
	}
}

func TestCategoryTreeEmptyAndDeep(t *testing.T) {
	roots, err := NewCategoryService(&memoryRepo{}).Tree(context.Background())
	if err != nil || roots == nil || len(roots) != 0 {
		t.Fatalf("roots=%#v err=%v", roots, err)
	}
	// A chain far deeper than any recursion limit still builds.
	const depth = 50_000
	r := &memoryRepo{}
	for i := 1; i <= depth; i++ {
		var parent *string
		if i > 1 {
			parent = ptr(idN(i - 1))
		}
		r.seed(idN(i), fmt.Sprintf("n%07d", i), fmt.Sprintf("s%d", i), parent)
	}
	roots, err = NewCategoryService(r).Tree(context.Background())
	if err != nil || len(roots) != 1 {
		t.Fatalf("roots=%d err=%v", len(roots), err)
	}
	n := 1
	for node := roots[0]; len(node.Children) > 0; node = node.Children[0] {
		n++
	}
	if n != depth {
		t.Fatalf("depth=%d want %d", n, depth)
	}
}

func TestCategoryUpdatePartial(t *testing.T) {
	r := threeLevels()
	s := NewCategoryService(r)
	before := r.cats[1]
	got, err := s.Update(context.Background(), idN(2), CategoryUpdate{Name: ptr("  Renamed ")})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Renamed" || got.Slug != before.Slug || got.ParentID == nil || *got.ParentID != idN(1) {
		t.Fatalf("got=%+v", got)
	}
	if !got.UpdatedAt.After(before.UpdatedAt) || !got.CreatedAt.Equal(before.CreatedAt) {
		t.Fatalf("created=%v updated=%v", got.CreatedAt, got.UpdatedAt)
	}
	// Only the name is sent to the repository.
	if r.updated.Slug != nil || r.updated.Parent.Set || *r.updated.Name != "Renamed" {
		t.Fatalf("repository update=%+v", r.updated)
	}
	got, err = s.Update(context.Background(), strings.ToUpper(idN(2)), CategoryUpdate{Slug: ptr("new-slug")})
	if err != nil || got.Slug != "new-slug" || got.Name != "Renamed" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	if r.updated.Name != nil {
		t.Fatalf("name was sent: %+v", r.updated)
	}
}

func TestCategoryUpdateParent(t *testing.T) {
	r := threeLevels()
	s := NewCategoryService(r)
	got, err := s.Update(context.Background(), idN(3), CategoryUpdate{Parent: ParentChange{Set: true}})
	if err != nil || got.ParentID != nil || !r.updated.Parent.Set || r.updated.Parent.ID != nil {
		t.Fatalf("to root: got=%+v err=%v sent=%+v", got, err, r.updated.Parent)
	}
	got, err = s.Update(context.Background(), idN(3), CategoryUpdate{Parent: ParentChange{Set: true, ID: ptr(strings.ToUpper(idN(4)))}})
	if err != nil || got.ParentID == nil || *got.ParentID != idN(4) || *r.updated.Parent.ID != idN(4) {
		t.Fatalf("move: got=%+v err=%v", got, err)
	}
}

func TestCategoryUpdateValidation(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   string
		in   CategoryUpdate
		want []apperror.FieldError
	}{
		{"bad id", "nope", CategoryUpdate{Name: ptr("n")}, []apperror.FieldError{field("id", "uuid")}},
		{"nothing to update", idN(1), CategoryUpdate{}, nil},
		{"blank name", idN(1), CategoryUpdate{Name: ptr(" ")}, []apperror.FieldError{field("name", "required")}},
		{"name max", idN(1), CategoryUpdate{Name: ptr(strings.Repeat("a", 256))}, []apperror.FieldError{field("name", "max")}},
		{"name NUL", idN(1), CategoryUpdate{Name: ptr("\x00")}, []apperror.FieldError{field("name", "format")}},
		{"slug required", idN(1), CategoryUpdate{Slug: ptr("")}, []apperror.FieldError{field("slug", "required")}},
		{"slug max", idN(1), CategoryUpdate{Slug: ptr(strings.Repeat("a", 256))}, []apperror.FieldError{field("slug", "max")}},
		{"slug format", idN(1), CategoryUpdate{Slug: ptr("A")}, []apperror.FieldError{field("slug", "format")}},
		{"parent uuid", idN(1), CategoryUpdate{Parent: ParentChange{Set: true, ID: ptr("x")}}, []apperror.FieldError{field("parent_id", "uuid")}},
		{"all", idN(1), CategoryUpdate{Name: ptr(""), Slug: ptr("A"), Parent: ParentChange{Set: true, ID: ptr("x")}},
			[]apperror.FieldError{field("name", "required"), field("slug", "format"), field("parent_id", "uuid")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := threeLevels()
			_, err := NewCategoryService(r).Update(context.Background(), tc.id, tc.in)
			requireApp(t, err, apperror.Validation, tc.want...)
			if r.writes != 0 {
				t.Fatal("invalid input reached the repository")
			}
		})
	}
}

// TestCategoryUpdateParentRejections: a parent that is the category itself or
// one of its descendants is a conflict, a missing parent is a validation
// error, and nothing changes in either case.
func TestCategoryUpdateParentRejections(t *testing.T) {
	for _, tc := range []struct {
		name   string
		id     string
		parent string
		check  func(*testing.T, error)
	}{
		{"itself", idN(1), idN(1), func(t *testing.T, err error) { requireApp(t, err, apperror.Conflict) }},
		{"child", idN(1), idN(2), func(t *testing.T, err error) { requireApp(t, err, apperror.Conflict) }},
		{"grandchild", idN(1), idN(3), func(t *testing.T, err error) { requireApp(t, err, apperror.Conflict) }},
		{"itself upper case", idN(1), strings.ToUpper(idN(1)), func(t *testing.T, err error) { requireApp(t, err, apperror.Conflict) }},
		{"missing", idN(1), unknownID, func(t *testing.T, err error) {
			requireApp(t, err, apperror.Validation, field("parent_id", "exists"))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := threeLevels()
			before := append([]Category{}, r.cats...)
			_, err := NewCategoryService(r).Update(context.Background(), tc.id, CategoryUpdate{Parent: ParentChange{Set: true, ID: ptr(tc.parent)}})
			tc.check(t, err)
			if !reflect.DeepEqual(r.cats, before) {
				t.Fatalf("data changed: %+v", r.cats)
			}
		})
	}
}

func TestCategoryUpdateSlug(t *testing.T) {
	r := threeLevels()
	s := NewCategoryService(r)
	_, err := s.Update(context.Background(), idN(2), CategoryUpdate{Slug: ptr("root")})
	requireApp(t, err, apperror.Conflict)
	if r.cats[1].Slug != "child" {
		t.Fatal("conflicting update changed the slug")
	}
	got, err := s.Update(context.Background(), idN(2), CategoryUpdate{Slug: ptr("child")})
	if err != nil || got.Slug != "child" {
		t.Fatalf("own slug: got=%+v err=%v", got, err)
	}
	_, err = s.Update(context.Background(), unknownID, CategoryUpdate{Name: ptr("n")})
	requireApp(t, err, apperror.NotFound)
}

func TestCategoryDelete(t *testing.T) {
	r := threeLevels()
	s := NewCategoryService(r)
	err := s.Delete(context.Background(), idN(1))
	requireApp(t, err, apperror.Conflict)
	if len(r.cats) != 4 {
		t.Fatal("category with children was deleted")
	}
	if err := s.Delete(context.Background(), strings.ToUpper(idN(3))); err != nil || len(r.cats) != 3 {
		t.Fatalf("delete leaf: %v", err)
	}
	requireApp(t, s.Delete(context.Background(), idN(3)), apperror.NotFound)
	requireApp(t, s.Delete(context.Background(), unknownID), apperror.NotFound)
	requireApp(t, s.Delete(context.Background(), "nope"), apperror.Validation, field("id", "uuid"))
}

func TestCategoryUnexpectedErrorIsInternal(t *testing.T) {
	boom := errors.New("connection reset")
	for name, call := range map[string]func(*CategoryService) error{
		"create": func(s *CategoryService) error {
			_, err := s.Create(context.Background(), CategoryInput{Name: "n", Slug: "s"})
			return err
		},
		"get":  func(s *CategoryService) error { _, err := s.Get(context.Background(), idN(1)); return err },
		"list": func(s *CategoryService) error { _, err := s.List(context.Background(), 1, 20); return err },
		"tree": func(s *CategoryService) error { _, err := s.Tree(context.Background()); return err },
		"update": func(s *CategoryService) error {
			_, err := s.Update(context.Background(), idN(1), CategoryUpdate{Name: ptr("n")})
			return err
		},
		"delete": func(s *CategoryService) error { return s.Delete(context.Background(), idN(1)) },
	} {
		t.Run(name, func(t *testing.T) {
			err := call(NewCategoryService(&memoryRepo{err: boom}))
			app := requireApp(t, err, apperror.Internal)
			if !errors.Is(err, boom) || app.PublicMessage != "" {
				t.Fatalf("err=%v message=%q", err, app.PublicMessage)
			}
		})
	}
}

func TestCategoryTreeManualOrder(t *testing.T) {
	r := threeLevels()
	r.cats[0].SortOrder = 1 // Root after Other, which keeps 0
	r.cats[3].SortOrder = 0
	r.seed(idN(5), "Alpha", "alpha", ptr(idN(1)))
	r.cats[4].SortOrder = 1 // Alpha after Child (0)
	roots, err := NewCategoryService(r).Tree(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if roots[0].Category.Name != "Other" || roots[1].Category.Name != "Root" {
		t.Fatalf("roots=%v", roots)
	}
	if kids := roots[1].Children; kids[0].Category.Name != "Child" || kids[1].Category.Name != "Alpha" {
		t.Fatalf("children=%v", kids)
	}
}

func TestCategoryMove(t *testing.T) {
	r := threeLevels()
	s := NewCategoryService(r)
	if _, err := s.Move(context.Background(), strings.ToUpper(idN(1)), MoveDown); err != nil || r.moved != MoveDown {
		t.Fatalf("move: %v %q", err, r.moved)
	}
	_, err := s.Move(context.Background(), unknownID, MoveUp)
	requireApp(t, err, apperror.NotFound)
	_, err = s.Move(context.Background(), "nope", MoveUp)
	requireApp(t, err, apperror.Validation, field("id", "uuid"))
	writes := r.writes
	_, err = s.Move(context.Background(), idN(1), "sideways")
	requireApp(t, err, apperror.Validation, field("direction", "format"))
	if r.writes != writes {
		t.Fatal("invalid direction reached the repository")
	}
}
