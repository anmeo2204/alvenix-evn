package contenthttp

import (
	"net/url"
	"reflect"
	"strings"
	"testing"

	"golang-core/backend/internal/modules/content"
	"golang-core/backend/internal/shared/apperror"
)

const (
	filterCategoryID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	filterTagID      = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	filterOtherID    = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
)

func TestParseListQueryLinkFilters(t *testing.T) {
	defaults := content.ListParams{Page: 1, PerPage: 20, Sort: "created_at", Order: "desc"}
	with := func(category, tag string) content.ListParams {
		p := defaults
		p.CategoryID, p.TagID = category, tag
		return p
	}
	for _, tc := range []struct {
		name  string
		query string
		want  content.ListParams
	}{
		{"absent", "", defaults},
		{"category", "category_id=" + filterCategoryID, with(filterCategoryID, "")},
		{"tag", "tag_id=" + filterTagID, with("", filterTagID)},
		{"both", "category_id=" + filterCategoryID + "&tag_id=" + filterTagID, with(filterCategoryID, filterTagID)},
		{"uppercase is lowercased", "category_id=" + strings.ToUpper(filterCategoryID) + "&tag_id=" + strings.ToUpper(filterTagID), with(filterCategoryID, filterTagID)},
		{"unknown valid uuid passes through", "category_id=" + filterOtherID, with(filterOtherID, "")},
		{"repeated category_id uses the first", "category_id=" + filterCategoryID + "&category_id=" + filterOtherID, with(filterCategoryID, "")},
		{"repeated tag_id uses the first", "tag_id=" + filterTagID + "&tag_id=" + filterOtherID, with("", filterTagID)},
		{"repeated first valid second malformed", "category_id=" + filterCategoryID + "&category_id=nope&tag_id=" + filterTagID + "&tag_id=", with(filterCategoryID, filterTagID)},
		{"combined with other params", "status=published&sort=title&order=asc&page=2&per_page=5&category_id=" + filterCategoryID,
			content.ListParams{Page: 2, PerPage: 5, Sort: "title", Order: "asc", Status: "published", CategoryID: filterCategoryID}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q, err := url.ParseQuery(tc.query)
			if err != nil {
				t.Fatal(err)
			}
			got, err := parseListQuery(q)
			if err != nil || got != tc.want {
				t.Fatalf("got %+v err=%v, want %+v", got, err, tc.want)
			}
		})
	}
}

func TestParseListQueryLinkFilterErrors(t *testing.T) {
	for _, tc := range []struct {
		name  string
		query string
		want  []apperror.FieldError
	}{
		{"empty category_id", "category_id=", []apperror.FieldError{{Field: "category_id", Code: "uuid"}}},
		{"empty tag_id", "tag_id=", []apperror.FieldError{{Field: "tag_id", Code: "uuid"}}},
		{"bare category_id", "category_id", []apperror.FieldError{{Field: "category_id", Code: "uuid"}}},
		{"malformed category_id", "category_id=nope", []apperror.FieldError{{Field: "category_id", Code: "uuid"}}},
		{"malformed tag_id", "tag_id=1234", []apperror.FieldError{{Field: "tag_id", Code: "uuid"}}},
		{"uuid without dashes", "tag_id=aaaaaaaaaaaa4aaa8aaaaaaaaaaaaaaa", []apperror.FieldError{{Field: "tag_id", Code: "uuid"}}},
		{"uuid with a trailing newline", "category_id=" + url.QueryEscape(filterCategoryID+"\n"), []apperror.FieldError{{Field: "category_id", Code: "uuid"}}},
		{"first value empty, second valid", "category_id=&category_id=" + filterCategoryID, []apperror.FieldError{{Field: "category_id", Code: "uuid"}}},
		{"first value malformed, second valid", "tag_id=nope&tag_id=" + filterTagID, []apperror.FieldError{{Field: "tag_id", Code: "uuid"}}},
		{"both malformed", "category_id=x&tag_id=y", []apperror.FieldError{{Field: "category_id", Code: "uuid"}, {Field: "tag_id", Code: "uuid"}}},
		{"with a page type error", "page=abc&category_id=x", []apperror.FieldError{{Field: "page", Code: "type"}, {Field: "category_id", Code: "uuid"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q, err := url.ParseQuery(tc.query)
			if err != nil {
				t.Fatal(err)
			}
			got, err := parseListQuery(q)
			appErr, ok := err.(*apperror.Error)
			if !ok || appErr.Kind != apperror.Validation || !reflect.DeepEqual(appErr.Fields, tc.want) {
				t.Fatalf("err=%v, want validation %v", err, tc.want)
			}
			if got != (content.ListParams{}) {
				t.Fatalf("params returned with an error: %+v", got)
			}
		})
	}
}

func TestListLinkFiltersOverHTTP(t *testing.T) {
	repo := seeded(3)
	router := newRouter(repo)

	got := do(router, "GET", "/api/v1/contents?category_id="+strings.ToUpper(filterCategoryID)+"&tag_id="+filterTagID, "", readHeaders)
	got.requireNoStoreOK(t)
	if repo.lastList.CategoryID != filterCategoryID || repo.lastList.TagID != filterTagID {
		t.Fatalf("filters not forwarded lowercase: %+v", repo.lastList)
	}

	// An unknown valid id matches nothing and is not an error. The fake
	// repository ignores the filter, so only the status and forwarding count.
	repo.listed = false
	got = do(router, "GET", "/api/v1/contents?category_id="+filterOtherID, "", readHeaders)
	if got.status != 200 || !repo.listed || repo.lastList.CategoryID != filterOtherID {
		t.Fatalf("unknown id: %d %s %+v", got.status, got.raw, repo.lastList)
	}

	// The first value of a repeated parameter wins.
	do(router, "GET", "/api/v1/contents?category_id="+filterCategoryID+"&category_id="+filterOtherID+"&tag_id="+filterTagID+"&tag_id="+filterOtherID, "", readHeaders)
	if repo.lastList.CategoryID != filterCategoryID || repo.lastList.TagID != filterTagID {
		t.Fatalf("repeated params: %+v", repo.lastList)
	}

	// Malformed and empty values are 400 with the field and code uuid, before
	// the repository is asked.
	for _, tc := range []struct{ query, field string }{
		{"category_id=", "category_id"}, {"category_id=nope", "category_id"},
		{"tag_id=", "tag_id"}, {"tag_id=nope", "tag_id"},
	} {
		repo.listed = false
		got = do(router, "GET", "/api/v1/contents?"+tc.query, "", readHeaders)
		code, details := got.errorBody(t)
		if got.status != 400 || code != "VALIDATION_ERROR" || !reflect.DeepEqual(details, []apperror.FieldError{{Field: tc.field, Code: "uuid"}}) {
			t.Fatalf("%s: %d %s", tc.query, got.status, got.raw)
		}
		if repo.listed {
			t.Fatalf("%s reached the repository", tc.query)
		}
		if v := got.header.Values("Cache-Control"); len(v) != 1 || v[0] != "no-store" {
			t.Fatalf("Cache-Control=%q", v)
		}
	}

	// No new parameter: same params and the same 7-field objects as before.
	got = do(router, "GET", "/api/v1/contents", "", readHeaders)
	var body listBody
	got.decode(t, &body)
	if want := (content.ListParams{Page: 1, PerPage: 20, Sort: "created_at", Order: "desc"}); repo.lastList != want {
		t.Fatalf("defaults changed: %+v", repo.lastList)
	}
	if len(body.Data.Items) != 3 || len(body.Data.Items[0]) != 7 {
		t.Fatalf("list response changed: %s", got.raw)
	}
}

func (r reply) requireNoStoreOK(t *testing.T) {
	t.Helper()
	if v := r.header.Values("Cache-Control"); r.status != 200 || len(v) != 1 || v[0] != "no-store" {
		t.Fatalf("status=%d Cache-Control=%q body=%s", r.status, v, r.raw)
	}
}
