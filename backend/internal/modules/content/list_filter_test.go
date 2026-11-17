package content

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"golang-core/backend/internal/shared/apperror"
)

const (
	filterCategoryID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	filterTagID      = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
)

func TestListLinkFilterValidation(t *testing.T) {
	valid := ListParams{Page: 1, PerPage: 20, Sort: SortCreatedAt, Order: OrderDesc}
	for name, tc := range map[string]struct {
		mutate func(*ListParams)
		want   []apperror.FieldError
	}{
		"category malformed": {func(p *ListParams) { p.CategoryID = "nope" }, []apperror.FieldError{{Field: "category_id", Code: "uuid"}}},
		"tag malformed":      {func(p *ListParams) { p.TagID = "nope" }, []apperror.FieldError{{Field: "tag_id", Code: "uuid"}}},
		"category with newline": {func(p *ListParams) { p.CategoryID = filterCategoryID + "\n" },
			[]apperror.FieldError{{Field: "category_id", Code: "uuid"}}},
		"both malformed": {func(p *ListParams) { p.CategoryID, p.TagID = "x", "y" },
			[]apperror.FieldError{{Field: "category_id", Code: "uuid"}, {Field: "tag_id", Code: "uuid"}}},
		"with another error": {func(p *ListParams) { p.Page, p.TagID = 0, "y" },
			[]apperror.FieldError{{Field: "page", Code: "min"}, {Field: "tag_id", Code: "uuid"}}},
	} {
		t.Run(name, func(t *testing.T) {
			repo := &memoryRepo{}
			p := valid
			tc.mutate(&p)
			_, err := NewService(repo).List(context.Background(), p)
			if got := fieldsOf(t, err, apperror.Validation); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("fields = %+v, want %+v", got, tc.want)
			}
			if repo.lastList != (ListParams{}) {
				t.Fatal("invalid params reached the repository")
			}
		})
	}
}

func TestListLinkFiltersReachRepositoryLowercase(t *testing.T) {
	for name, tc := range map[string]struct{ category, tag, wantCategory, wantTag string }{
		"none":      {"", "", "", ""},
		"category":  {filterCategoryID, "", filterCategoryID, ""},
		"tag":       {"", filterTagID, "", filterTagID},
		"uppercase": {strings.ToUpper(filterCategoryID), strings.ToUpper(filterTagID), filterCategoryID, filterTagID},
	} {
		t.Run(name, func(t *testing.T) {
			repo := &memoryRepo{}
			p := ListParams{Page: 1, PerPage: 20, Sort: SortTitle, Order: OrderAsc, Status: StatusPublished, CategoryID: tc.category, TagID: tc.tag}
			result, err := NewService(repo).List(context.Background(), p)
			if err != nil || result.Items == nil {
				t.Fatalf("err=%v items=%#v", err, result.Items)
			}
			want := p
			want.CategoryID, want.TagID = tc.wantCategory, tc.wantTag
			if repo.lastList != want {
				t.Fatalf("repository got %+v, want %+v", repo.lastList, want)
			}
		})
	}
}
