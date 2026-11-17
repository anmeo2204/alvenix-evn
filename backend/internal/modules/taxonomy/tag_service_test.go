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

// tagRepo is an in-memory Repository for the tag methods. The embedded nil
// interface makes any category or content-link call panic.
type tagRepo struct {
	Repository
	tags    []Tag
	writes  int // Create, Update and Delete calls
	reads   int // every other tag call
	err     error
	created Tag
	updated TagUpdate
	tick    int
}

func (r *tagRepo) seed(id, name, slug string) {
	r.tags = append(r.tags, Tag{ID: id, Name: name, Slug: slug, CreatedAt: baseTime, UpdatedAt: baseTime})
}

func (r *tagRepo) find(id string) int {
	for i, t := range r.tags {
		if t.ID == id {
			return i
		}
	}
	return -1
}

func (r *tagRepo) CreateTag(_ context.Context, t Tag) (Tag, error) {
	r.writes++
	r.created = t
	if r.err != nil {
		return Tag{}, r.err
	}
	for _, other := range r.tags {
		if other.Slug == t.Slug {
			return Tag{}, ErrTagSlugTaken
		}
	}
	t.ID = fmt.Sprintf("00000000-0000-4000-8000-%012d", len(r.tags)+1)
	t.CreatedAt, t.UpdatedAt = baseTime, baseTime
	r.tags = append(r.tags, t)
	return t, nil
}

func (r *tagRepo) TagByID(_ context.Context, id string) (Tag, error) {
	r.reads++
	if r.err != nil {
		return Tag{}, r.err
	}
	if i := r.find(id); i >= 0 {
		return r.tags[i], nil
	}
	return Tag{}, ErrTagNotFound
}

func (r *tagRepo) ListTags(_ context.Context, limit, offset int) ([]Tag, int, error) {
	r.reads++
	if r.err != nil {
		return nil, 0, r.err
	}
	all := append([]Tag{}, r.tags...)
	sort.Slice(all, func(i, j int) bool {
		if all[i].Name != all[j].Name {
			return all[i].Name < all[j].Name // byte order, like collation C
		}
		return all[i].ID < all[j].ID
	})
	start := min(offset, len(all))
	return all[start:min(start+limit, len(all))], len(all), nil
}

func (r *tagRepo) UpdateTag(_ context.Context, id string, u TagUpdate) (Tag, error) {
	r.writes++
	r.updated = u
	if r.err != nil {
		return Tag{}, r.err
	}
	i := r.find(id)
	if i < 0 {
		return Tag{}, ErrTagNotFound
	}
	if u.Slug != nil {
		for j, other := range r.tags {
			if j != i && other.Slug == *u.Slug {
				return Tag{}, ErrTagSlugTaken
			}
		}
	}
	t := r.tags[i]
	if u.Name != nil {
		t.Name = *u.Name
	}
	if u.Slug != nil {
		t.Slug = *u.Slug
	}
	r.tick++
	t.UpdatedAt = baseTime.Add(time.Duration(r.tick) * time.Minute)
	r.tags[i] = t
	return t, nil
}

func (r *tagRepo) DeleteTag(_ context.Context, id string) error {
	r.writes++
	if r.err != nil {
		return r.err
	}
	i := r.find(id)
	if i < 0 {
		return ErrTagNotFound
	}
	r.tags = append(r.tags[:i], r.tags[i+1:]...)
	return nil
}

// threeTags seeds Go(1), Rust(2) and Zig(3).
func threeTags() *tagRepo {
	r := &tagRepo{}
	r.seed(idN(1), "Go", "go")
	r.seed(idN(2), "Rust", "rust")
	r.seed(idN(3), "Zig", "zig")
	return r
}

func TestTagCreate(t *testing.T) {
	r := &tagRepo{}
	s := NewTagService(r)
	got, err := s.Create(context.Background(), TagInput{Name: "  Go lang \t", Slug: "go-lang"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Go lang" || got.Slug != "go-lang" || got.ID == "" || r.created.Name != "Go lang" {
		t.Fatalf("got=%+v stored=%+v", got, r.created)
	}
}

func TestTagCreateValidation(t *testing.T) {
	long := strings.Repeat("a", 256)
	for _, tc := range []struct {
		name string
		in   TagInput
		want []apperror.FieldError
	}{
		{"empty name", TagInput{Slug: "s"}, []apperror.FieldError{field("name", "required")}},
		{"blank name", TagInput{Name: " \t\n", Slug: "s"}, []apperror.FieldError{field("name", "required")}},
		{"name over 255 runes", TagInput{Name: strings.Repeat("é", 256), Slug: "s"}, []apperror.FieldError{field("name", "max")}},
		{"name NUL", TagInput{Name: "a\x00b", Slug: "s"}, []apperror.FieldError{field("name", "format")}},
		{"empty slug", TagInput{Name: "n"}, []apperror.FieldError{field("slug", "required")}},
		{"slug over 255", TagInput{Name: "n", Slug: long}, []apperror.FieldError{field("slug", "max")}},
		{"slug upper case", TagInput{Name: "n", Slug: "Upper"}, []apperror.FieldError{field("slug", "format")}},
		{"slug with space", TagInput{Name: "n", Slug: "a b"}, []apperror.FieldError{field("slug", "format")}},
		{"slug is not trimmed", TagInput{Name: "n", Slug: " a"}, []apperror.FieldError{field("slug", "format")}},
		{"slug underscore", TagInput{Name: "n", Slug: "a_b"}, []apperror.FieldError{field("slug", "format")}},
		{"both", TagInput{Name: "", Slug: "BAD"}, []apperror.FieldError{field("name", "required"), field("slug", "format")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &tagRepo{}
			_, err := NewTagService(r).Create(context.Background(), tc.in)
			requireApp(t, err, apperror.Validation, tc.want...)
			if r.writes != 0 {
				t.Fatal("invalid input reached the repository")
			}
		})
	}
	// A name of exactly 255 runes and a slug of exactly 255 bytes are valid.
	in := TagInput{Name: strings.Repeat("é", 255), Slug: strings.Repeat("a", 255)}
	if _, err := NewTagService(&tagRepo{}).Create(context.Background(), in); err != nil {
		t.Fatal(err)
	}
}

func TestTagCreateSlugConflict(t *testing.T) {
	r := threeTags()
	_, err := NewTagService(r).Create(context.Background(), TagInput{Name: "x", Slug: "go"})
	app := requireApp(t, err, apperror.Conflict)
	if !errors.Is(err, ErrTagSlugTaken) || app.PublicMessage != "Slug already exists" {
		t.Fatalf("err=%v message=%q", err, app.PublicMessage)
	}
	if len(r.tags) != 3 {
		t.Fatal("rejected create stored something")
	}
}

// A tag may reuse the slug of a category: the two tables are separate.
func TestTagSlugMayEqualCategorySlug(t *testing.T) {
	cats := threeLevels()
	if _, err := NewCategoryService(cats).Create(context.Background(), CategoryInput{Name: "Shared", Slug: "shared"}); err != nil {
		t.Fatal(err)
	}
	if _, err := NewTagService(&tagRepo{}).Create(context.Background(), TagInput{Name: "Shared", Slug: "shared"}); err != nil {
		t.Fatalf("tag with a category's slug: %v", err)
	}
}

func TestTagGet(t *testing.T) {
	s := NewTagService(threeTags())
	got, err := s.Get(context.Background(), strings.ToUpper(idN(2)))
	if err != nil || got.ID != idN(2) {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	_, err = s.Get(context.Background(), "nope")
	requireApp(t, err, apperror.Validation, field("id", "uuid"))
	_, err = s.Get(context.Background(), unknownID)
	app := requireApp(t, err, apperror.NotFound)
	if app.PublicMessage != "Tag not found" || !errors.Is(err, ErrTagNotFound) {
		t.Fatalf("err=%v message=%q", err, app.PublicMessage)
	}
}

func TestTagListPagination(t *testing.T) {
	r := &tagRepo{}
	for i, name := range []string{"b", "a", "c", "B", "a"} {
		r.seed(idN(5-i), name, fmt.Sprintf("s%d", i))
	}
	s := NewTagService(r)
	page, err := s.List(context.Background(), 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	// Byte order: "B" < "a" < "b" < "c"; equal names order by id.
	var names []string
	for _, tag := range page.Items {
		names = append(names, tag.Name+tag.ID[len(tag.ID)-1:])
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
	empty, err := NewTagService(&tagRepo{}).List(context.Background(), DefaultPage, DefaultPerPage)
	if err != nil || empty.Items == nil || empty.Total != 0 || empty.TotalPages != 0 {
		t.Fatalf("empty=%+v err=%v", empty, err)
	}
}

func TestTagListValidation(t *testing.T) {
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
			r := &tagRepo{}
			_, err := NewTagService(r).List(context.Background(), tc.page, tc.perPage)
			requireApp(t, err, apperror.Validation, tc.want...)
			if r.reads != 0 {
				t.Fatal("invalid input reached the repository")
			}
		})
	}
	if _, err := NewTagService(&tagRepo{}).List(context.Background(), MaxPage, MaxPerPage); err != nil {
		t.Fatal(err)
	}
}

func TestTagUpdatePartial(t *testing.T) {
	r := threeTags()
	s := NewTagService(r)
	before := r.tags[1]
	got, err := s.Update(context.Background(), idN(2), TagUpdate{Name: ptr("  Renamed ")})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Renamed" || got.Slug != before.Slug {
		t.Fatalf("got=%+v", got)
	}
	if !got.UpdatedAt.After(before.UpdatedAt) || !got.CreatedAt.Equal(before.CreatedAt) {
		t.Fatalf("created=%v updated=%v", got.CreatedAt, got.UpdatedAt)
	}
	// Only the name is sent to the repository.
	if r.updated.Slug != nil || *r.updated.Name != "Renamed" {
		t.Fatalf("repository update=%+v", r.updated)
	}
	got, err = s.Update(context.Background(), strings.ToUpper(idN(2)), TagUpdate{Slug: ptr("new-slug")})
	if err != nil || got.Slug != "new-slug" || got.Name != "Renamed" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	if r.updated.Name != nil {
		t.Fatalf("name was sent: %+v", r.updated)
	}
}

func TestTagUpdateValidation(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   string
		in   TagUpdate
		want []apperror.FieldError
	}{
		{"bad id", "nope", TagUpdate{Name: ptr("n")}, []apperror.FieldError{field("id", "uuid")}},
		{"bad id before empty update", "nope", TagUpdate{}, []apperror.FieldError{field("id", "uuid")}},
		{"nothing to update", idN(1), TagUpdate{}, nil},
		{"blank name", idN(1), TagUpdate{Name: ptr(" ")}, []apperror.FieldError{field("name", "required")}},
		{"name max", idN(1), TagUpdate{Name: ptr(strings.Repeat("a", 256))}, []apperror.FieldError{field("name", "max")}},
		{"name NUL", idN(1), TagUpdate{Name: ptr("\x00")}, []apperror.FieldError{field("name", "format")}},
		{"slug required", idN(1), TagUpdate{Slug: ptr("")}, []apperror.FieldError{field("slug", "required")}},
		{"slug max", idN(1), TagUpdate{Slug: ptr(strings.Repeat("a", 256))}, []apperror.FieldError{field("slug", "max")}},
		{"slug format", idN(1), TagUpdate{Slug: ptr("A")}, []apperror.FieldError{field("slug", "format")}},
		{"both", idN(1), TagUpdate{Name: ptr(""), Slug: ptr("A")}, []apperror.FieldError{field("name", "required"), field("slug", "format")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := threeTags()
			_, err := NewTagService(r).Update(context.Background(), tc.id, tc.in)
			requireApp(t, err, apperror.Validation, tc.want...)
			if r.writes != 0 {
				t.Fatal("invalid input reached the repository")
			}
		})
	}
}

func TestTagUpdateSlug(t *testing.T) {
	r := threeTags()
	s := NewTagService(r)
	_, err := s.Update(context.Background(), idN(2), TagUpdate{Slug: ptr("go")})
	requireApp(t, err, apperror.Conflict)
	if r.tags[1].Slug != "rust" {
		t.Fatal("conflicting update changed the slug")
	}
	got, err := s.Update(context.Background(), idN(2), TagUpdate{Slug: ptr("rust")})
	if err != nil || got.Slug != "rust" {
		t.Fatalf("own slug: got=%+v err=%v", got, err)
	}
	_, err = s.Update(context.Background(), unknownID, TagUpdate{Name: ptr("n")})
	requireApp(t, err, apperror.NotFound)
}

func TestTagDelete(t *testing.T) {
	r := threeTags()
	s := NewTagService(r)
	if err := s.Delete(context.Background(), strings.ToUpper(idN(3))); err != nil || len(r.tags) != 2 {
		t.Fatalf("delete: %v", err)
	}
	requireApp(t, s.Delete(context.Background(), idN(3)), apperror.NotFound)
	requireApp(t, s.Delete(context.Background(), unknownID), apperror.NotFound)
	requireApp(t, s.Delete(context.Background(), "nope"), apperror.Validation, field("id", "uuid"))
}

func TestTagUnexpectedErrorIsInternal(t *testing.T) {
	boom := errors.New("connection reset")
	for name, call := range map[string]func(*TagService) error{
		"create": func(s *TagService) error {
			_, err := s.Create(context.Background(), TagInput{Name: "n", Slug: "s"})
			return err
		},
		"get":  func(s *TagService) error { _, err := s.Get(context.Background(), idN(1)); return err },
		"list": func(s *TagService) error { _, err := s.List(context.Background(), 1, 20); return err },
		"update": func(s *TagService) error {
			_, err := s.Update(context.Background(), idN(1), TagUpdate{Name: ptr("n")})
			return err
		},
		"delete": func(s *TagService) error { return s.Delete(context.Background(), idN(1)) },
	} {
		t.Run(name, func(t *testing.T) {
			err := call(NewTagService(&tagRepo{err: boom}))
			app := requireApp(t, err, apperror.Internal)
			if !errors.Is(err, boom) || app.PublicMessage != "" {
				t.Fatalf("err=%v message=%q", err, app.PublicMessage)
			}
		})
	}
}
