package content

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"golang-core/backend/internal/shared/apperror"
)

const testID = "123e4567-e89b-42d3-a456-426614174000"

type memoryRepo struct {
	created    []Content
	deleted    map[string]bool // soft-deleted IDs; their rows keep reserving the slug
	referenced map[string]bool // soft-deleted IDs media still references
	failure    error
	lastByID   string
	lastList   ListParams
	total      int
	items      []Content
	updates    []UpdateParams
	lastID     string // last id seen by Update or Delete
}

var updateTime = time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)

// live returns the index of the non-deleted row with this id, or -1.
func (r *memoryRepo) live(id string) int {
	for i, c := range r.created {
		if c.ID == id && !r.deleted[id] {
			return i
		}
	}
	return -1
}

func (r *memoryRepo) Update(_ context.Context, id string, p UpdateParams) (Content, error) {
	r.lastID = id
	r.updates = append(r.updates, p)
	if r.failure != nil {
		return Content{}, r.failure
	}
	i := r.live(id)
	if i < 0 {
		return Content{}, ErrNotFound
	}
	if p.Slug != nil {
		for j, other := range r.created {
			if j != i && other.Slug == *p.Slug {
				return Content{}, ErrSlugExists
			}
		}
	}
	c := r.created[i]
	if p.Title != nil {
		c.Title = *p.Title
	}
	if p.Slug != nil {
		c.Slug = *p.Slug
	}
	if p.Body != nil {
		c.Body = *p.Body
	}
	if p.Status != nil {
		c.Status = Status(*p.Status)
	}
	c.UpdatedAt = updateTime
	r.created[i] = c
	return c, nil
}

func (r *memoryRepo) Delete(_ context.Context, id string) error {
	r.lastID = id
	if r.failure != nil {
		return r.failure
	}
	if r.live(id) < 0 {
		return ErrNotFound
	}
	if r.deleted == nil {
		r.deleted = map[string]bool{}
	}
	r.deleted[id] = true
	return nil
}

func (r *memoryRepo) Create(_ context.Context, c Content) (Content, error) {
	if r.failure != nil {
		return Content{}, r.failure
	}
	for _, existing := range r.created {
		if existing.Slug == c.Slug {
			return Content{}, ErrSlugExists
		}
	}
	c.ID = testID
	c.CreatedAt = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	c.UpdatedAt = c.CreatedAt
	r.created = append(r.created, c)
	return c, nil
}
func (r *memoryRepo) ByID(_ context.Context, id string) (Content, error) {
	r.lastByID = id
	if r.failure != nil {
		return Content{}, r.failure
	}
	if i := r.live(id); i >= 0 {
		return r.created[i], nil
	}
	return Content{}, ErrNotFound
}
func (r *memoryRepo) List(_ context.Context, p ListParams) (ListResult, error) {
	r.lastList = p
	if r.failure != nil {
		return ListResult{}, r.failure
	}
	return ListResult{Items: r.items, Total: r.total}, nil
}

func fieldsOf(t *testing.T, err error, kind apperror.Kind) []apperror.FieldError {
	t.Helper()
	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.Kind != kind {
		t.Fatalf("expected %s application error, got %v", kind, err)
	}
	return appErr.Fields
}

func TestCreateNormalizesAndDefaults(t *testing.T) {
	repo := &memoryRepo{}
	got, err := NewService(repo).Create(context.Background(), CreateInput{Title: "  Hello \t\n", Slug: "my-first-post-2"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Hello" || got.Status != StatusDraft || got.Body != "" || got.ID != testID || got.CreatedAt.IsZero() {
		t.Fatalf("unexpected content: %+v", got)
	}
	got, err = NewService(repo).Create(context.Background(), CreateInput{Title: strings.Repeat("é", 255), Slug: strings.Repeat("a", 255), Body: " keep ", Status: "draft"})
	if err != nil || got.Status != StatusDraft || got.Body != " keep " {
		t.Fatalf("boundary create failed: %+v %v", got, err)
	}
}

func TestCreateValidation(t *testing.T) {
	for name, tc := range map[string]struct {
		in   CreateInput
		want []apperror.FieldError
	}{
		"empty title":      {CreateInput{Title: "", Slug: "a"}, []apperror.FieldError{{Field: "title", Code: "required"}}},
		"blank title":      {CreateInput{Title: " \t\n\u00a0", Slug: "a"}, []apperror.FieldError{{Field: "title", Code: "required"}}},
		"long title":       {CreateInput{Title: strings.Repeat("é", 256), Slug: "a"}, []apperror.FieldError{{Field: "title", Code: "max"}}},
		"title with NUL":   {CreateInput{Title: "a\x00b", Slug: "a"}, []apperror.FieldError{{Field: "title", Code: "format"}}},
		"missing slug":     {CreateInput{Title: "t"}, []apperror.FieldError{{Field: "slug", Code: "required"}}},
		"uppercase slug":   {CreateInput{Title: "t", Slug: "Abc"}, []apperror.FieldError{{Field: "slug", Code: "format"}}},
		"space slug":       {CreateInput{Title: "t", Slug: "a b"}, []apperror.FieldError{{Field: "slug", Code: "format"}}},
		"underscore slug":  {CreateInput{Title: "t", Slug: "a_b"}, []apperror.FieldError{{Field: "slug", Code: "format"}}},
		"newline slug":     {CreateInput{Title: "t", Slug: "abc\n"}, []apperror.FieldError{{Field: "slug", Code: "format"}}},
		"long slug":        {CreateInput{Title: "t", Slug: strings.Repeat("a", 256)}, []apperror.FieldError{{Field: "slug", Code: "max"}}},
		"bad status":       {CreateInput{Title: "t", Slug: "a", Status: "archived"}, []apperror.FieldError{{Field: "status", Code: "oneof"}}},
		"body with NUL":    {CreateInput{Title: "t", Slug: "a", Body: "\x00"}, []apperror.FieldError{{Field: "body", Code: "format"}}},
		"several problems": {CreateInput{Slug: "A", Status: "x"}, []apperror.FieldError{{Field: "title", Code: "required"}, {Field: "slug", Code: "format"}, {Field: "status", Code: "oneof"}}},
	} {
		t.Run(name, func(t *testing.T) {
			repo := &memoryRepo{}
			_, err := NewService(repo).Create(context.Background(), tc.in)
			if got := fieldsOf(t, err, apperror.Validation); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("fields = %+v, want %+v", got, tc.want)
			}
			if len(repo.created) != 0 {
				t.Fatal("invalid input reached the repository")
			}
		})
	}
}

func TestErrorTranslation(t *testing.T) {
	repo := &memoryRepo{}
	svc := NewService(repo)
	in := CreateInput{Title: "t", Slug: "same"}
	if _, err := svc.Create(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	_, err := svc.Create(context.Background(), in)
	fieldsOf(t, err, apperror.Conflict)
	if !errors.Is(err, ErrSlugExists) {
		t.Fatal("cause lost")
	}
	_, err = svc.Get(context.Background(), "00000000-0000-4000-8000-000000000000")
	fieldsOf(t, err, apperror.NotFound)

	boom := errors.New("driver detail")
	repo.failure = boom
	for name, call := range map[string]func() error{
		"create": func() error { _, err := svc.Create(context.Background(), in); return err },
		"get":    func() error { _, err := svc.Get(context.Background(), testID); return err },
		"update": func() error {
			_, err := svc.Update(context.Background(), testID, UpdateInput{Title: ptr("x")})
			return err
		},
		"delete": func() error { return svc.Delete(context.Background(), testID) },
		"list": func() error {
			_, err := svc.List(context.Background(), ListParams{Page: 1, PerPage: 1, Sort: SortTitle, Order: OrderAsc})
			return err
		},
	} {
		err := call()
		var appErr *apperror.Error
		if !errors.As(err, &appErr) || appErr.Kind != apperror.Internal || appErr.PublicMessage != "" || !errors.Is(err, boom) {
			t.Fatalf("%s: unexpected error %v", name, err)
		}
	}
}

func TestGetValidatesID(t *testing.T) {
	repo := &memoryRepo{}
	svc := NewService(repo)
	for _, id := range []string{"", "abc", "123e4567e89b42d3a456426614174000", "{" + testID + "}", testID + "x", "123e4567-e89b-42d3-a456-42661417400g"} {
		_, err := svc.Get(context.Background(), id)
		if got := fieldsOf(t, err, apperror.Validation); !reflect.DeepEqual(got, []apperror.FieldError{{Field: "id", Code: "uuid"}}) {
			t.Fatalf("%q: fields %+v", id, got)
		}
	}
	if repo.lastByID != "" {
		t.Fatal("invalid id reached the repository")
	}
	repo.created = []Content{{ID: testID, Title: "t"}}
	got, err := svc.Get(context.Background(), strings.ToUpper(testID))
	if err != nil || got.Title != "t" || repo.lastByID != testID {
		t.Fatalf("uppercase id: %+v %v lookup %q", got, err, repo.lastByID)
	}
}

func TestListValidation(t *testing.T) {
	valid := ListParams{Page: 1, PerPage: 20, Sort: SortCreatedAt, Order: OrderDesc}
	for name, tc := range map[string]struct {
		mutate func(*ListParams)
		want   apperror.FieldError
	}{
		"page zero":        {func(p *ListParams) { p.Page = 0 }, apperror.FieldError{Field: "page", Code: "min"}},
		"page negative":    {func(p *ListParams) { p.Page = -1 }, apperror.FieldError{Field: "page", Code: "min"}},
		"page too large":   {func(p *ListParams) { p.Page = MaxPage + 1 }, apperror.FieldError{Field: "page", Code: "max"}},
		"per_page zero":    {func(p *ListParams) { p.PerPage = 0 }, apperror.FieldError{Field: "per_page", Code: "min"}},
		"per_page 101":     {func(p *ListParams) { p.PerPage = 101 }, apperror.FieldError{Field: "per_page", Code: "max"}},
		"sort unknown":     {func(p *ListParams) { p.Sort = "slug" }, apperror.FieldError{Field: "sort", Code: "oneof"}},
		"sort injection":   {func(p *ListParams) { p.Sort = "title;DROP TABLE contents" }, apperror.FieldError{Field: "sort", Code: "oneof"}},
		"sort uppercase":   {func(p *ListParams) { p.Sort = "TITLE" }, apperror.FieldError{Field: "sort", Code: "oneof"}},
		"order unknown":    {func(p *ListParams) { p.Order = "up" }, apperror.FieldError{Field: "order", Code: "oneof"}},
		"order injection":  {func(p *ListParams) { p.Order = "asc; DELETE FROM contents" }, apperror.FieldError{Field: "order", Code: "oneof"}},
		"status unknown":   {func(p *ListParams) { p.Status = "deleted" }, apperror.FieldError{Field: "status", Code: "oneof"}},
		"status injection": {func(p *ListParams) { p.Status = "draft' OR '1'='1" }, apperror.FieldError{Field: "status", Code: "oneof"}},
	} {
		t.Run(name, func(t *testing.T) {
			repo := &memoryRepo{}
			p := valid
			tc.mutate(&p)
			_, err := NewService(repo).List(context.Background(), p)
			if got := fieldsOf(t, err, apperror.Validation); !reflect.DeepEqual(got, []apperror.FieldError{tc.want}) {
				t.Fatalf("fields = %+v, want %+v", got, tc.want)
			}
			if repo.lastList != (ListParams{}) {
				t.Fatal("invalid params reached the repository")
			}
		})
	}
}

func TestListPagination(t *testing.T) {
	for _, tc := range []struct {
		total, perPage, wantPages int
	}{{0, 20, 0}, {1, 20, 1}, {20, 20, 1}, {21, 20, 2}, {100, 100, 1}, {101, 100, 2}, {5, 1, 5}} {
		repo := &memoryRepo{total: tc.total}
		got, err := NewService(repo).List(context.Background(), ListParams{Page: 9, PerPage: tc.perPage, Sort: SortUpdatedAt, Order: OrderAsc, Status: StatusDraft})
		if err != nil {
			t.Fatal(err)
		}
		if got.TotalPages != tc.wantPages || got.Total != tc.total || got.Page != 9 || got.PerPage != tc.perPage || got.Items == nil || len(got.Items) != 0 {
			t.Fatalf("total=%d per_page=%d: %+v", tc.total, tc.perPage, got)
		}
		if repo.lastList.Status != StatusDraft || repo.lastList.Sort != SortUpdatedAt {
			t.Fatalf("params not forwarded: %+v", repo.lastList)
		}
	}
}

func ptr(s string) *string { return &s }

// seedOne returns a repository holding one live entry with testID.
func seedOne() *memoryRepo {
	return &memoryRepo{created: []Content{{
		ID: testID, Title: "Old title", Slug: "old-slug", Body: "old body", Status: StatusDraft,
		CreatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), UpdatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
	}}}
}

func TestUpdatePartialKeepsAbsentFields(t *testing.T) {
	for name, tc := range map[string]struct {
		in   UpdateInput
		want func(*Content)
	}{
		"title only":  {UpdateInput{Title: ptr("  New  ")}, func(c *Content) { c.Title = "New" }},
		"slug only":   {UpdateInput{Slug: ptr("new-slug")}, func(c *Content) { c.Slug = "new-slug" }},
		"body only":   {UpdateInput{Body: ptr("new body")}, func(c *Content) { c.Body = "new body" }},
		"empty body":  {UpdateInput{Body: ptr("")}, func(c *Content) { c.Body = "" }},
		"status only": {UpdateInput{Status: ptr("draft")}, func(c *Content) {}},
		"all fields": {UpdateInput{Title: ptr("T"), Slug: ptr("s"), Body: ptr("b"), Status: ptr("draft")},
			func(c *Content) { c.Title, c.Slug, c.Body = "T", "s", "b" }},
		"own slug": {UpdateInput{Slug: ptr("old-slug")}, func(c *Content) {}},
	} {
		t.Run(name, func(t *testing.T) {
			repo := seedOne()
			before := repo.created[0]
			got, err := NewService(repo).Update(context.Background(), strings.ToUpper(testID), tc.in)
			if err != nil {
				t.Fatal(err)
			}
			want := before
			tc.want(&want)
			want.UpdatedAt = updateTime
			if got != want {
				t.Fatalf("got %+v, want %+v", got, want)
			}
			if got.ID != before.ID || !got.CreatedAt.Equal(before.CreatedAt) || got.UpdatedAt.Equal(before.UpdatedAt) {
				t.Fatalf("id/created_at changed or updated_at not advanced: %+v", got)
			}
			if repo.lastID != testID {
				t.Fatalf("id not lowercased: %q", repo.lastID)
			}
			if stored, _ := NewService(repo).Get(context.Background(), testID); stored != want {
				t.Fatalf("stored %+v, want %+v", stored, want)
			}
		})
	}
}

func TestUpdateSendsOnlyPresentFieldsToRepository(t *testing.T) {
	repo := seedOne()
	if _, err := NewService(repo).Update(context.Background(), testID, UpdateInput{Title: ptr("  x "), Body: ptr("")}); err != nil {
		t.Fatal(err)
	}
	p := repo.updates[0]
	if p.Title == nil || *p.Title != "x" || p.Body == nil || *p.Body != "" || p.Slug != nil || p.Status != nil {
		t.Fatalf("params: %+v", p)
	}
}

func TestUpdateRequiresAField(t *testing.T) {
	repo := seedOne()
	_, err := NewService(repo).Update(context.Background(), testID, UpdateInput{})
	if got := fieldsOf(t, err, apperror.Validation); len(got) != 0 {
		t.Fatalf("fields: %+v", got)
	}
	if len(repo.updates) != 0 {
		t.Fatal("empty update reached the repository")
	}
}

func TestUpdateValidation(t *testing.T) {
	for name, tc := range map[string]struct {
		in   UpdateInput
		want []apperror.FieldError
	}{
		"empty title":      {UpdateInput{Title: ptr("")}, []apperror.FieldError{{Field: "title", Code: "required"}}},
		"blank title":      {UpdateInput{Title: ptr(" \t\n\u00a0")}, []apperror.FieldError{{Field: "title", Code: "required"}}},
		"long title":       {UpdateInput{Title: ptr(strings.Repeat("é", 256))}, []apperror.FieldError{{Field: "title", Code: "max"}}},
		"title with NUL":   {UpdateInput{Title: ptr("a\x00b")}, []apperror.FieldError{{Field: "title", Code: "format"}}},
		"empty slug":       {UpdateInput{Slug: ptr("")}, []apperror.FieldError{{Field: "slug", Code: "required"}}},
		"uppercase slug":   {UpdateInput{Slug: ptr("Abc")}, []apperror.FieldError{{Field: "slug", Code: "format"}}},
		"newline slug":     {UpdateInput{Slug: ptr("abc\n")}, []apperror.FieldError{{Field: "slug", Code: "format"}}},
		"long slug":        {UpdateInput{Slug: ptr(strings.Repeat("a", 256))}, []apperror.FieldError{{Field: "slug", Code: "max"}}},
		"body with NUL":    {UpdateInput{Body: ptr("\x00")}, []apperror.FieldError{{Field: "body", Code: "format"}}},
		"bad status":       {UpdateInput{Status: ptr("archived")}, []apperror.FieldError{{Field: "status", Code: "oneof"}}},
		"empty status":     {UpdateInput{Status: ptr("")}, []apperror.FieldError{{Field: "status", Code: "oneof"}}},
		"several problems": {UpdateInput{Title: ptr(""), Slug: ptr("A"), Body: ptr("\x00"), Status: ptr("x")}, []apperror.FieldError{{Field: "title", Code: "required"}, {Field: "slug", Code: "format"}, {Field: "body", Code: "format"}, {Field: "status", Code: "oneof"}}},
		"only invalid one": {UpdateInput{Title: ptr("fine"), Slug: ptr("A")}, []apperror.FieldError{{Field: "slug", Code: "format"}}},
	} {
		t.Run(name, func(t *testing.T) {
			repo := seedOne()
			_, err := NewService(repo).Update(context.Background(), testID, tc.in)
			if got := fieldsOf(t, err, apperror.Validation); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("fields = %+v, want %+v", got, tc.want)
			}
			if len(repo.updates) != 0 {
				t.Fatal("invalid input reached the repository")
			}
		})
	}
}

// TestUpdateCodesMatchCreate pins that PATCH reports the same code as POST for
// the same bad value.
func TestUpdateCodesMatchCreate(t *testing.T) {
	for name, tc := range map[string]struct {
		create CreateInput
		update UpdateInput
	}{
		"title required": {CreateInput{Title: " ", Slug: "a"}, UpdateInput{Title: ptr(" ")}},
		"title max":      {CreateInput{Title: strings.Repeat("x", 256), Slug: "a"}, UpdateInput{Title: ptr(strings.Repeat("x", 256))}},
		"title format":   {CreateInput{Title: "a\x00", Slug: "a"}, UpdateInput{Title: ptr("a\x00")}},
		"slug required":  {CreateInput{Title: "t"}, UpdateInput{Slug: ptr("")}},
		"slug max":       {CreateInput{Title: "t", Slug: strings.Repeat("a", 256)}, UpdateInput{Slug: ptr(strings.Repeat("a", 256))}},
		"slug format":    {CreateInput{Title: "t", Slug: "a_b"}, UpdateInput{Slug: ptr("a_b")}},
		"body format":    {CreateInput{Title: "t", Slug: "a", Body: "\x00"}, UpdateInput{Body: ptr("\x00")}},
		"status oneof":   {CreateInput{Title: "t", Slug: "a", Status: "x"}, UpdateInput{Status: ptr("x")}},
	} {
		t.Run(name, func(t *testing.T) {
			_, createErr := NewService(&memoryRepo{}).Create(context.Background(), tc.create)
			_, updateErr := NewService(seedOne()).Update(context.Background(), testID, tc.update)
			c, u := fieldsOf(t, createErr, apperror.Validation), fieldsOf(t, updateErr, apperror.Validation)
			if !reflect.DeepEqual(c, u) {
				t.Fatalf("create %+v, update %+v", c, u)
			}
		})
	}
}

func TestUpdateAndDeleteValidateID(t *testing.T) {
	for _, id := range []string{"", "abc", "123e4567e89b42d3a456426614174000", "{" + testID + "}", testID + "x"} {
		repo := seedOne()
		svc := NewService(repo)
		_, err := svc.Update(context.Background(), id, UpdateInput{Title: ptr("x")})
		want := []apperror.FieldError{{Field: "id", Code: "uuid"}}
		if got := fieldsOf(t, err, apperror.Validation); !reflect.DeepEqual(got, want) {
			t.Fatalf("update %q: %+v", id, got)
		}
		if got := fieldsOf(t, svc.Delete(context.Background(), id), apperror.Validation); !reflect.DeepEqual(got, want) {
			t.Fatalf("delete %q: %+v", id, got)
		}
		if repo.lastID != "" || len(repo.updates) != 0 {
			t.Fatalf("invalid id %q reached the repository", id)
		}
	}
}

func TestUpdateNotFoundAndSlugConflict(t *testing.T) {
	repo := seedOne()
	repo.created = append(repo.created, Content{ID: "00000000-0000-4000-8000-000000000002", Title: "Other", Slug: "taken", Status: StatusDraft})
	svc := NewService(repo)

	_, err := svc.Update(context.Background(), "00000000-0000-4000-8000-0000000000ff", UpdateInput{Title: ptr("x")})
	fieldsOf(t, err, apperror.NotFound)
	if !errors.Is(err, ErrNotFound) {
		t.Fatal("cause lost")
	}

	_, err = svc.Update(context.Background(), testID, UpdateInput{Slug: ptr("taken")})
	fieldsOf(t, err, apperror.Conflict)
	if !errors.Is(err, ErrSlugExists) {
		t.Fatal("cause lost")
	}
	if got, _ := svc.Get(context.Background(), testID); got.Slug != "old-slug" {
		t.Fatalf("rejected update changed the row: %+v", got)
	}

	if err := svc.Delete(context.Background(), testID); err != nil {
		t.Fatal(err)
	}
	_, err = svc.Update(context.Background(), testID, UpdateInput{Title: ptr("x")})
	fieldsOf(t, err, apperror.NotFound)
}

func TestDeleteSoftDeletes(t *testing.T) {
	repo := seedOne()
	svc := NewService(repo)
	if err := svc.Delete(context.Background(), strings.ToUpper(testID)); err != nil {
		t.Fatal(err)
	}
	if repo.lastID != testID {
		t.Fatalf("id not lowercased: %q", repo.lastID)
	}
	_, err := svc.Get(context.Background(), testID)
	fieldsOf(t, err, apperror.NotFound)
	err = svc.Delete(context.Background(), testID)
	fieldsOf(t, err, apperror.NotFound)
	if !errors.Is(err, ErrNotFound) {
		t.Fatal("cause lost")
	}
	// The slug of a deleted entry stays reserved.
	_, err = svc.Create(context.Background(), CreateInput{Title: "t", Slug: "old-slug"})
	fieldsOf(t, err, apperror.Conflict)
}

func (r *memoryRepo) Undelete(_ context.Context, id string) (Content, error) {
	for i, c := range r.created {
		if c.ID == id && r.deleted[id] {
			delete(r.deleted, id)
			c.UpdatedAt = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
			r.created[i] = c
			return c, nil
		}
	}
	return Content{}, ErrNotFound
}

func (r *memoryRepo) Purge(_ context.Context, id string) error {
	for i, c := range r.created {
		if c.ID == id && r.deleted[id] {
			if r.referenced[id] {
				return ErrReferenced
			}
			r.created = append(r.created[:i], r.created[i+1:]...)
			delete(r.deleted, id)
			return nil
		}
	}
	return ErrNotFound
}

func (r *memoryRepo) ListDeleted(_ context.Context, page, perPage int) (DeletedListResult, error) {
	var all []DeletedContent
	for _, c := range r.created {
		if r.deleted[c.ID] {
			all = append(all, DeletedContent{Content: c, DeletedAt: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)})
		}
	}
	start := min((page-1)*perPage, len(all))
	end := min(start+perPage, len(all))
	return DeletedListResult{Items: all[start:end], Total: len(all)}, nil
}

func TestPurgeAndUndeleteServiceErrors(t *testing.T) {
	repo := &memoryRepo{}
	svc := NewService(repo)
	ctx := context.Background()
	c, _ := svc.Create(ctx, CreateInput{Title: "T", Slug: "t", Body: "b"})
	if err := svc.Purge(ctx, "nope"); err == nil {
		t.Fatal("malformed id accepted")
	}
	if err := svc.Purge(ctx, c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("live purge: %v", err)
	}
	_ = svc.Delete(ctx, c.ID)
	repo.referenced = map[string]bool{c.ID: true}
	var appErr *apperror.Error
	if err := svc.Purge(ctx, c.ID); !errors.As(err, &appErr) || appErr.Kind != apperror.Conflict {
		t.Fatalf("referenced purge: %v", err)
	}
	if _, err := svc.Undelete(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ListDeleted(ctx, 0, 10); err == nil {
		t.Fatal("page 0 accepted")
	}
	res, err := svc.ListDeleted(ctx, 1, 10)
	if err != nil || res.Items == nil || res.TotalPages != 0 {
		t.Fatalf("%+v %v", res, err)
	}
}
