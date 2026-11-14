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
	created  []Content
	failure  error
	lastByID string
	lastList ListParams
	total    int
	items    []Content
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
	for _, c := range r.created {
		if c.ID == id {
			return c, nil
		}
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
	got, err = NewService(repo).Create(context.Background(), CreateInput{Title: strings.Repeat("é", 255), Slug: strings.Repeat("a", 255), Body: " keep ", Status: "published"})
	if err != nil || got.Status != StatusPublished || got.Body != " keep " {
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
		"status unknown":   {func(p *ListParams) { p.Status = "archived" }, apperror.FieldError{Field: "status", Code: "oneof"}},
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
