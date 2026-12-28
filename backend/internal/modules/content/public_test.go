package content

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"golang-core/backend/internal/shared/apperror"
)

// publicFake records calls and returns canned results.
type publicFake struct {
	listResult  ListResult
	listErr     error
	listCalls   int
	gotPage     int
	gotPerPage  int
	bySlug      map[string]Content
	slugErr     error
	slugCalls   int
	lastSlugArg string
}

func (f *publicFake) ListPublished(_ context.Context, page, perPage int) (ListResult, error) {
	f.listCalls++
	f.gotPage, f.gotPerPage = page, perPage
	return f.listResult, f.listErr
}

func (f *publicFake) PublishedBySlug(_ context.Context, slug string) (Content, error) {
	f.slugCalls++
	f.lastSlugArg = slug
	if f.slugErr != nil {
		return Content{}, f.slugErr
	}
	if c, ok := f.bySlug[slug]; ok {
		return c, nil
	}
	return Content{}, ErrNotFound
}

func asAppError(t *testing.T, err error, kind apperror.Kind) *apperror.Error {
	t.Helper()
	var appErr *apperror.Error
	if !errors.As(err, &appErr) || appErr.Kind != kind {
		t.Fatalf("error = %v, want application error of kind %v", err, kind)
	}
	return appErr
}

func TestPublicListPublishedValidation(t *testing.T) {
	for name, tc := range map[string]struct {
		page, perPage int
		want          []apperror.FieldError
	}{
		"page zero":        {0, 20, []apperror.FieldError{{Field: "page", Code: "min"}}},
		"page negative":    {-1, 20, []apperror.FieldError{{Field: "page", Code: "min"}}},
		"page too large":   {MaxPage + 1, 20, []apperror.FieldError{{Field: "page", Code: "max"}}},
		"per_page zero":    {1, 0, []apperror.FieldError{{Field: "per_page", Code: "min"}}},
		"per_page too big": {1, MaxPerPage + 1, []apperror.FieldError{{Field: "per_page", Code: "max"}}},
		"both":             {0, MaxPerPage + 1, []apperror.FieldError{{Field: "page", Code: "min"}, {Field: "per_page", Code: "max"}}},
	} {
		t.Run(name, func(t *testing.T) {
			repo := &publicFake{}
			_, err := NewPublicService(repo).ListPublished(context.Background(), tc.page, tc.perPage)
			appErr := asAppError(t, err, apperror.Validation)
			if !reflect.DeepEqual(appErr.Fields, tc.want) {
				t.Fatalf("fields = %+v, want %+v", appErr.Fields, tc.want)
			}
			if repo.listCalls != 0 {
				t.Fatal("invalid params reached the repository")
			}
		})
	}
}

func TestPublicListPublishedBounds(t *testing.T) {
	repo := &publicFake{}
	if _, err := NewPublicService(repo).ListPublished(context.Background(), MaxPage, MaxPerPage); err != nil {
		t.Fatalf("limits must be accepted: %v", err)
	}
	if repo.gotPage != MaxPage || repo.gotPerPage != MaxPerPage {
		t.Fatalf("repository got page %d per_page %d", repo.gotPage, repo.gotPerPage)
	}
}

func TestPublicListPublishedFillsMetadata(t *testing.T) {
	for name, tc := range map[string]struct {
		total, perPage, wantPages int
	}{
		"empty":        {0, 20, 0},
		"one":          {1, 20, 1},
		"exact":        {40, 20, 2},
		"remainder":    {41, 20, 3},
		"per page 1":   {3, 1, 3},
		"per page 100": {101, 100, 2},
	} {
		t.Run(name, func(t *testing.T) {
			repo := &publicFake{listResult: ListResult{Total: tc.total}}
			got, err := NewPublicService(repo).ListPublished(context.Background(), 2, tc.perPage)
			if err != nil {
				t.Fatal(err)
			}
			if got.Page != 2 || got.PerPage != tc.perPage || got.Total != tc.total || got.TotalPages != tc.wantPages {
				t.Fatalf("result = %+v", got)
			}
			if got.Items == nil || len(got.Items) != 0 {
				t.Fatalf("Items must be a non-nil empty slice, got %#v", got.Items)
			}
		})
	}
}

func TestPublicListPublishedKeepsItems(t *testing.T) {
	repo := &publicFake{listResult: ListResult{Items: []Content{{ID: "a"}, {ID: "b"}}, Total: 2}}
	got, err := NewPublicService(repo).ListPublished(context.Background(), 1, 20)
	if err != nil || len(got.Items) != 2 || got.Items[0].ID != "a" || got.TotalPages != 1 {
		t.Fatalf("result = %+v, err = %v", got, err)
	}
}

func TestPublicListPublishedRepositoryFailureIsInternal(t *testing.T) {
	cause := errors.New("driver detail secret-value")
	_, err := NewPublicService(&publicFake{listErr: cause}).ListPublished(context.Background(), 1, 20)
	appErr := asAppError(t, err, apperror.Internal)
	if !errors.Is(err, cause) || len(appErr.Fields) != 0 || strings.Contains(appErr.PublicMessage, "secret-value") {
		t.Fatalf("unexpected internal error %+v", appErr)
	}
}

func TestPublicGetBySlugFound(t *testing.T) {
	repo := &publicFake{bySlug: map[string]Content{"hello-1": {ID: "x", Slug: "hello-1"}}}
	got, err := NewPublicService(repo).GetBySlug(context.Background(), "hello-1")
	if err != nil || got.ID != "x" || repo.lastSlugArg != "hello-1" {
		t.Fatalf("got %+v, err %v, slug arg %q", got, err, repo.lastSlugArg)
	}
}

func TestPublicGetBySlugMissesAreIdentical(t *testing.T) {
	var want *apperror.Error
	for name, slug := range map[string]string{
		"unknown":       "no-such-slug",
		"empty":         "",
		"uppercase":     "Hello",
		"underscore":    "a_b",
		"space":         "a b",
		"slash":         "a/b",
		"newline":       "abc\n",
		"non ascii":     "caf\u00e9",
		"percent":       "a%20b",
		"nul":           "a\x00b",
		"too long":      strings.Repeat("a", maxSlugLength+1),
		"max length ok": strings.Repeat("a", maxSlugLength),
	} {
		t.Run(name, func(t *testing.T) {
			repo := &publicFake{}
			_, err := NewPublicService(repo).GetBySlug(context.Background(), slug)
			appErr := asAppError(t, err, apperror.NotFound)
			if len(appErr.Fields) != 0 || appErr.PublicMessage != "" {
				t.Fatalf("not found must carry no fields and the default message: %+v", appErr)
			}
			if !errors.Is(err, ErrNotFound) {
				t.Fatal("cause must wrap ErrNotFound")
			}
			if want == nil {
				want = appErr
			} else if appErr.Kind != want.Kind || appErr.PublicMessage != want.PublicMessage {
				t.Fatalf("miss differs: %+v vs %+v", appErr, want)
			}
		})
	}
}

func TestPublicGetBySlugRejectsBadShapeBeforeRepository(t *testing.T) {
	for _, slug := range []string{"", "UPPER", "a_b", "a b", "a/b", "abc\n", strings.Repeat("a", maxSlugLength+1)} {
		repo := &publicFake{}
		if _, err := NewPublicService(repo).GetBySlug(context.Background(), slug); err == nil {
			t.Fatalf("slug %q: expected an error", slug)
		}
		if repo.slugCalls != 0 {
			t.Fatalf("slug %q reached the repository", slug)
		}
	}
	repo := &publicFake{}
	_, _ = NewPublicService(repo).GetBySlug(context.Background(), strings.Repeat("a", maxSlugLength))
	if repo.slugCalls != 1 {
		t.Fatal("a 255-byte valid slug must reach the repository")
	}
}

func TestPublicGetBySlugRepositoryFailureIsInternal(t *testing.T) {
	cause := errors.New("driver detail secret-value")
	_, err := NewPublicService(&publicFake{slugErr: cause}).GetBySlug(context.Background(), "ok-slug")
	appErr := asAppError(t, err, apperror.Internal)
	if !errors.Is(err, cause) || len(appErr.Fields) != 0 || strings.Contains(appErr.PublicMessage, "secret-value") {
		t.Fatalf("unexpected internal error %+v", appErr)
	}
}
