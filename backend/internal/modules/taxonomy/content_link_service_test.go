package taxonomy

import (
	"context"
	"errors"
	"sort"
	"strings"
	"testing"

	"golang-core/backend/internal/shared/apperror"
)

// linkRepo is an in-memory Repository for the content-link methods. The
// embedded nil interface makes any other call panic. It follows the contract:
// the content is checked first, a reference that does not exist fails the whole
// replace and leaves the links unchanged.
type linkRepo struct {
	Repository
	contents   map[string]bool // live content ids
	categories map[string]Category
	tags       map[string]Tag
	catLinks   map[string][]string // content id -> category ids
	tagLinks   map[string][]string
	err        error
	replaces   int
	lastIDs    []string
	lastNil    bool
	nilResult  bool // return nil slices to prove the service never passes nil on
}

func newLinkRepo() *linkRepo {
	r := &linkRepo{
		contents:   map[string]bool{idN(100): true},
		categories: map[string]Category{},
		tags:       map[string]Tag{},
		catLinks:   map[string][]string{},
		tagLinks:   map[string][]string{},
	}
	r.categories[idN(1)] = Category{ID: idN(1), Name: "Zeta", Slug: "zeta"}
	r.categories[idN(2)] = Category{ID: idN(2), Name: "Alpha", Slug: "alpha"}
	r.categories[idN(3)] = Category{ID: idN(3), Name: "Alpha", Slug: "alpha-2"}
	r.tags[idN(1)] = Tag{ID: idN(1), Name: "Zeta", Slug: "zeta"}
	r.tags[idN(2)] = Tag{ID: idN(2), Name: "Alpha", Slug: "alpha"}
	r.tags[idN(3)] = Tag{ID: idN(3), Name: "Alpha", Slug: "alpha-2"}
	r.categories[letterID] = Category{ID: letterID, Name: "Beta", Slug: "beta"}
	r.tags[letterID] = Tag{ID: letterID, Name: "Beta", Slug: "beta"}
	return r
}

func (r *linkRepo) categoriesOf(content string) []Category {
	var out []Category
	for _, id := range r.catLinks[content] {
		out = append(out, r.categories[id])
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (r *linkRepo) tagsOf(content string) []Tag {
	var out []Tag
	for _, id := range r.tagLinks[content] {
		out = append(out, r.tags[id])
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (r *linkRepo) CategoriesOfContent(_ context.Context, id string) ([]Category, error) {
	if r.err != nil {
		return nil, r.err
	}
	if !r.contents[id] {
		return nil, ErrContentNotFound
	}
	if r.nilResult {
		return nil, nil
	}
	return append([]Category{}, r.categoriesOf(id)...), nil
}

func (r *linkRepo) TagsOfContent(_ context.Context, id string) ([]Tag, error) {
	if r.err != nil {
		return nil, r.err
	}
	if !r.contents[id] {
		return nil, ErrContentNotFound
	}
	if r.nilResult {
		return nil, nil
	}
	return append([]Tag{}, r.tagsOf(id)...), nil
}

func (r *linkRepo) ReplaceContentCategories(_ context.Context, content string, ids []string) ([]Category, error) {
	r.replaces++
	r.lastIDs, r.lastNil = ids, ids == nil
	if r.err != nil {
		return nil, r.err
	}
	if !r.contents[content] {
		return nil, ErrContentNotFound
	}
	for _, id := range ids {
		if _, ok := r.categories[id]; !ok {
			return nil, ErrCategoryRefNotFound
		}
	}
	r.catLinks[content] = append([]string{}, ids...)
	if r.nilResult {
		return nil, nil
	}
	return r.categoriesOf(content), nil
}

func (r *linkRepo) ReplaceContentTags(_ context.Context, content string, ids []string) ([]Tag, error) {
	r.replaces++
	r.lastIDs, r.lastNil = ids, ids == nil
	if r.err != nil {
		return nil, r.err
	}
	if !r.contents[content] {
		return nil, ErrContentNotFound
	}
	for _, id := range ids {
		if _, ok := r.tags[id]; !ok {
			return nil, ErrTagRefNotFound
		}
	}
	r.tagLinks[content] = append([]string{}, ids...)
	if r.nilResult {
		return nil, nil
	}
	return r.tagsOf(content), nil
}

// letterID has hex letters, so its upper-case form differs from it.
const letterID = "abcdefab-cdef-4abc-8def-abcdefabcdef"

var upperLetterID = strings.ToUpper(letterID)

func catIDs(items []Category) []string {
	out := []string{}
	for _, c := range items {
		out = append(out, c.ID)
	}
	return out
}

func tagIDs(items []Tag) []string {
	out := []string{}
	for _, c := range items {
		out = append(out, c.ID)
	}
	return out
}

func equalIDs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestContentLinkReplaceAndRead(t *testing.T) {
	r := newLinkRepo()
	s := NewContentLinkService(r)
	ctx := context.Background()

	// Sorted by name then id: Alpha(2), Alpha(3), Zeta(1).
	got, err := s.SetCategories(ctx, idN(100), []string{idN(1), idN(3), idN(2)})
	if err != nil || !equalIDs(catIDs(got), []string{idN(2), idN(3), idN(1)}) {
		t.Fatalf("categories=%v err=%v", catIDs(got), err)
	}
	read, err := s.Categories(ctx, idN(100))
	if err != nil || !equalIDs(catIDs(read), catIDs(got)) {
		t.Fatalf("read=%v err=%v", catIDs(read), err)
	}
	// A second replace swaps the whole set.
	got, err = s.SetCategories(ctx, idN(100), []string{idN(3)})
	if err != nil || !equalIDs(catIDs(got), []string{idN(3)}) {
		t.Fatalf("categories=%v err=%v", catIDs(got), err)
	}
	// An empty list clears and returns a non-nil empty slice.
	got, err = s.SetCategories(ctx, idN(100), []string{})
	if err != nil || got == nil || len(got) != 0 || r.lastNil {
		t.Fatalf("categories=%#v err=%v lastNil=%v", got, err, r.lastNil)
	}
	if read, err = s.Categories(ctx, idN(100)); err != nil || read == nil || len(read) != 0 {
		t.Fatalf("read=%#v err=%v", read, err)
	}

	tags, err := s.SetTags(ctx, idN(100), []string{idN(1), idN(3), idN(2)})
	if err != nil || !equalIDs(tagIDs(tags), []string{idN(2), idN(3), idN(1)}) {
		t.Fatalf("tags=%v err=%v", tagIDs(tags), err)
	}
	readTags, err := s.Tags(ctx, idN(100))
	if err != nil || !equalIDs(tagIDs(readTags), tagIDs(tags)) {
		t.Fatalf("read=%v err=%v", tagIDs(readTags), err)
	}
	tags, err = s.SetTags(ctx, idN(100), []string{})
	if err != nil || tags == nil || len(tags) != 0 || r.lastNil {
		t.Fatalf("tags=%#v err=%v lastNil=%v", tags, err, r.lastNil)
	}
	if readTags, err = s.Tags(ctx, idN(100)); err != nil || readTags == nil || len(readTags) != 0 {
		t.Fatalf("read=%#v err=%v", readTags, err)
	}
}

// A repository that returns nil slices still gives the caller empty slices.
func TestContentLinkNilResultsBecomeEmpty(t *testing.T) {
	r := newLinkRepo()
	r.nilResult = true
	s := NewContentLinkService(r)
	ctx := context.Background()
	if got, err := s.Categories(ctx, idN(100)); err != nil || got == nil {
		t.Fatalf("Categories=%#v err=%v", got, err)
	}
	if got, err := s.Tags(ctx, idN(100)); err != nil || got == nil {
		t.Fatalf("Tags=%#v err=%v", got, err)
	}
	if got, err := s.SetCategories(ctx, idN(100), nil); err != nil || got == nil || r.lastNil {
		t.Fatalf("SetCategories=%#v err=%v lastNil=%v", got, err, r.lastNil)
	}
	if got, err := s.SetTags(ctx, idN(100), nil); err != nil || got == nil || r.lastNil {
		t.Fatalf("SetTags=%#v err=%v lastNil=%v", got, err, r.lastNil)
	}
}

// The ids reach the repository lowercase, in the given order.
func TestContentLinkLowercasesIDs(t *testing.T) {
	r := newLinkRepo()
	s := NewContentLinkService(r)
	r.contents[letterID] = true
	upperContent := upperLetterID
	if _, err := s.SetCategories(context.Background(), upperContent, []string{upperLetterID, idN(2)}); err != nil {
		t.Fatal(err)
	}
	if !equalIDs(r.lastIDs, []string{letterID, idN(2)}) || len(r.catLinks[letterID]) != 2 {
		t.Fatalf("ids=%v", r.lastIDs)
	}
	if got, err := s.Tags(context.Background(), upperContent); err != nil || len(got) != 0 {
		t.Fatalf("got=%v err=%v", got, err)
	}
}

func TestContentLinkValidation(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   string
		ids  []string
		want []apperror.FieldError
	}{
		{"malformed content id", "not-a-uuid", []string{idN(1)}, []apperror.FieldError{field("id", "uuid")}},
		{"malformed content id beats bad list", "not-a-uuid", []string{"bad", "bad"}, []apperror.FieldError{field("id", "uuid")}},
		{"empty content id", "", []string{}, []apperror.FieldError{field("id", "uuid")}},
		{"malformed element", idN(100), []string{idN(1), "nope"}, []apperror.FieldError{field("FIELD", "uuid")}},
		{"empty string element", idN(100), []string{""}, []apperror.FieldError{field("FIELD", "uuid")}},
		{"trailing newline element", idN(100), []string{idN(1) + "\n"}, []apperror.FieldError{field("FIELD", "uuid")}},
		{"duplicate", idN(100), []string{idN(1), idN(1)}, []apperror.FieldError{field("FIELD", "unique")}},
		{"duplicate differing in case", idN(100), []string{letterID, upperLetterID}, []apperror.FieldError{field("FIELD", "unique")}},
		{"uuid wins over unique", idN(100), []string{idN(1), idN(1), "nope"}, []apperror.FieldError{field("FIELD", "uuid")}},
	} {
		for _, kind := range []string{"categories", "tags"} {
			t.Run(tc.name+" "+kind, func(t *testing.T) {
				r := newLinkRepo()
				s := NewContentLinkService(r)
				var err error
				if kind == "categories" {
					_, err = s.SetCategories(context.Background(), tc.id, tc.ids)
				} else {
					_, err = s.SetTags(context.Background(), tc.id, tc.ids)
				}
				want := make([]apperror.FieldError, len(tc.want))
				for i, f := range tc.want {
					want[i] = f
					if f.Field == "FIELD" {
						want[i].Field = kind
					}
				}
				requireApp(t, err, apperror.Validation, want...)
				if r.replaces != 0 {
					t.Fatal("invalid input reached the repository")
				}
			})
		}
	}
	// GET with a malformed id never reaches the repository either.
	s := NewContentLinkService(newLinkRepo())
	_, err := s.Categories(context.Background(), "x")
	requireApp(t, err, apperror.Validation, field("id", "uuid"))
	_, err = s.Tags(context.Background(), "x")
	requireApp(t, err, apperror.Validation, field("id", "uuid"))
}

func TestContentLinkErrorMapping(t *testing.T) {
	ctx := context.Background()
	unknown := idN(999)

	// Unknown reference: 400 exists on the matching field, links unchanged.
	r := newLinkRepo()
	r.catLinks[idN(100)] = []string{idN(2)}
	r.tagLinks[idN(100)] = []string{idN(2)}
	s := NewContentLinkService(r)
	_, err := s.SetCategories(ctx, idN(100), []string{idN(1), unknown})
	app := requireApp(t, err, apperror.Validation, field("categories", "exists"))
	if !errors.Is(err, ErrCategoryRefNotFound) || app.PublicMessage != "" {
		t.Fatalf("err=%v message=%q", err, app.PublicMessage)
	}
	_, err = s.SetTags(ctx, idN(100), []string{unknown, idN(1)})
	requireApp(t, err, apperror.Validation, field("tags", "exists"))
	if !errors.Is(err, ErrTagRefNotFound) {
		t.Fatalf("cause lost: %v", err)
	}
	if !equalIDs(r.catLinks[idN(100)], []string{idN(2)}) || !equalIDs(r.tagLinks[idN(100)], []string{idN(2)}) {
		t.Fatal("a rejected replace changed the links")
	}

	// Unknown or soft-deleted content is 404, also when a reference is unknown
	// too: the content check comes first.
	for name, call := range map[string]func() error{
		"get categories": func() error { _, err := s.Categories(ctx, unknown); return err },
		"get tags":       func() error { _, err := s.Tags(ctx, unknown); return err },
		"set categories": func() error { _, err := s.SetCategories(ctx, unknown, []string{idN(1)}); return err },
		"set tags":       func() error { _, err := s.SetTags(ctx, unknown, []string{idN(1)}); return err },
		"set categories with unknown ref": func() error {
			_, err := s.SetCategories(ctx, unknown, []string{idN(998)})
			return err
		},
		"set tags with unknown ref": func() error { _, err := s.SetTags(ctx, unknown, []string{idN(998)}); return err },
	} {
		t.Run(name, func(t *testing.T) {
			err := call()
			app := requireApp(t, err, apperror.NotFound)
			if !errors.Is(err, ErrContentNotFound) || app.PublicMessage != "Content not found" {
				t.Fatalf("err=%v message=%q", err, app.PublicMessage)
			}
		})
	}

	// Anything else is internal with the cause kept and no public message.
	boom := errors.New("connection refused: secret-host")
	r.err = boom
	for name, call := range map[string]func() error{
		"get categories": func() error { _, err := s.Categories(ctx, idN(100)); return err },
		"get tags":       func() error { _, err := s.Tags(ctx, idN(100)); return err },
		"set categories": func() error { _, err := s.SetCategories(ctx, idN(100), []string{idN(1)}); return err },
		"set tags":       func() error { _, err := s.SetTags(ctx, idN(100), []string{idN(1)}); return err },
	} {
		t.Run("internal "+name, func(t *testing.T) {
			err := call()
			app := requireApp(t, err, apperror.Internal)
			if !errors.Is(err, boom) || app.PublicMessage != "" {
				t.Fatalf("err=%v message=%q", err, app.PublicMessage)
			}
		})
	}
}
