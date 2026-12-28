package postgres

import (
	"errors"
	"slices"
	"testing"

	"golang-core/backend/internal/modules/taxonomy"
	"golang-core/backend/internal/shared/apperror"
)

func requireLinkError(t *testing.T, err error, kind apperror.Kind, fields ...apperror.FieldError) {
	t.Helper()
	var app *apperror.Error
	if !errors.As(err, &app) || app.Kind != kind {
		t.Fatalf("err=%v, want %s", err, kind)
	}
	if len(app.Fields) != len(fields) {
		t.Fatalf("fields=%v, want %v", app.Fields, fields)
	}
	for i, f := range fields {
		if app.Fields[i] != f {
			t.Fatalf("fields=%v, want %v", app.Fields, fields)
		}
	}
}

// TestIntegrationContentLinkService runs the service over the real repository:
// replace, replace again, clear, atomic failure, 404 before exists, and a PUT
// that never touches contents.
func TestIntegrationContentLinkService(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	service := taxonomy.NewContentLinkService(repo)
	contentID := insertContent(t, ctx, pool, "linked")
	other := insertContent(t, ctx, pool, "other")

	zeta := mustCategory(t, repo, "Zeta", "zeta", nil)
	alpha := mustCategory(t, repo, "Alpha", "alpha", &zeta.ID)
	alpha2 := mustCategory(t, repo, "Alpha", "alpha-2", nil)
	one := mustTag(t, repo, "Zeta", "zeta")
	two := mustTag(t, repo, "Alpha", "alpha")
	three := mustTag(t, repo, "Alpha", "alpha-2")
	categoryOrder := []string{alpha.ID, alpha2.ID, zeta.ID}
	slices.SortFunc(categoryOrder[:2], func(a, b string) int {
		if a < b {
			return -1
		}
		return 1
	})
	tagOrder := []string{two.ID, three.ID, one.ID}
	slices.SortFunc(tagOrder[:2], func(a, b string) int {
		if a < b {
			return -1
		}
		return 1
	})

	contentsBefore := tableText(t, ctx, pool, "contents")

	// Empty to begin with: [] and not nil.
	if got, err := service.Categories(ctx, contentID); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("empty categories: %#v %v", got, err)
	}
	if got, err := service.Tags(ctx, contentID); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("empty tags: %#v %v", got, err)
	}

	// Replace sorted by name then id; the id may be upper case.
	cats, err := service.SetCategories(ctx, contentID, []string{zeta.ID, alpha2.ID, alpha.ID})
	if err != nil || !slices.Equal(categoryIDs(cats), categoryOrder) {
		t.Fatalf("set categories: %v %v, want %v", categoryIDs(cats), err, categoryOrder)
	}
	if got, err := service.Categories(ctx, contentID); err != nil || !slices.Equal(categoryIDs(got), categoryOrder) {
		t.Fatalf("read categories: %v %v", categoryIDs(got), err)
	}
	tags, err := service.SetTags(ctx, contentID, []string{one.ID, three.ID, two.ID})
	if err != nil || !slices.Equal(tagIDs(tags), tagOrder) {
		t.Fatalf("set tags: %v %v, want %v", tagIDs(tags), err, tagOrder)
	}
	if got, err := service.Tags(ctx, contentID); err != nil || !slices.Equal(tagIDs(got), tagOrder) {
		t.Fatalf("read tags: %v %v", tagIDs(got), err)
	}

	// A second PUT with another list replaces the whole set.
	cats, err = service.SetCategories(ctx, contentID, []string{alpha2.ID, zeta.ID})
	want := []string{alpha2.ID, zeta.ID}
	if err != nil || !slices.Equal(categoryIDs(cats), want) {
		t.Fatalf("replace categories: %v %v", categoryIDs(cats), err)
	}
	if got, _ := service.Categories(ctx, contentID); !slices.Equal(categoryIDs(got), want) {
		t.Fatalf("read after replace: %v", categoryIDs(got))
	}
	tags, err = service.SetTags(ctx, contentID, []string{three.ID})
	if err != nil || !slices.Equal(tagIDs(tags), []string{three.ID}) {
		t.Fatalf("replace tags: %v %v", tagIDs(tags), err)
	}

	// Another content is never touched by these calls.
	if n := queryInt(t, ctx, pool, `SELECT count(*) FROM content_categories WHERE content_id = $1::uuid`, other); n != 0 {
		t.Fatalf("other content got %d category links", n)
	}

	// An unknown id among valid ones: 400 exists, and neither list changes.
	linksBefore := tableText(t, ctx, pool, "content_categories") + "#" + tableText(t, ctx, pool, "content_tags")
	_, err = service.SetCategories(ctx, contentID, []string{alpha.ID, missingID, zeta.ID})
	requireLinkError(t, err, apperror.Validation, apperror.FieldError{Field: "categories", Code: "exists"})
	_, err = service.SetTags(ctx, contentID, []string{one.ID, missingID})
	requireLinkError(t, err, apperror.Validation, apperror.FieldError{Field: "tags", Code: "exists"})
	// A tag id is not a category id and the other way round.
	_, err = service.SetCategories(ctx, contentID, []string{one.ID})
	requireLinkError(t, err, apperror.Validation, apperror.FieldError{Field: "categories", Code: "exists"})
	if after := tableText(t, ctx, pool, "content_categories") + "#" + tableText(t, ctx, pool, "content_tags"); after != linksBefore {
		t.Fatalf("a rejected PUT changed the links:\nbefore %s\nafter  %s", linksBefore, after)
	}
	if got, _ := service.Categories(ctx, contentID); !slices.Equal(categoryIDs(got), want) {
		t.Fatalf("categories after rejected PUT: %v", categoryIDs(got))
	}

	// Validation errors never reach the database either.
	_, err = service.SetTags(ctx, contentID, []string{one.ID, one.ID})
	requireLinkError(t, err, apperror.Validation, apperror.FieldError{Field: "tags", Code: "unique"})
	_, err = service.SetCategories(ctx, "not-a-uuid", nil)
	requireLinkError(t, err, apperror.Validation, apperror.FieldError{Field: "id", Code: "uuid"})
	if after := tableText(t, ctx, pool, "content_categories") + "#" + tableText(t, ctx, pool, "content_tags"); after != linksBefore {
		t.Fatal("a validation error changed the links")
	}

	// Content that does not exist: 404 on GET and PUT, and 404 wins over exists.
	for _, call := range []func() error{
		func() error { _, err := service.Categories(ctx, missingID); return err },
		func() error { _, err := service.Tags(ctx, missingID); return err },
		func() error { _, err := service.SetCategories(ctx, missingID, []string{zeta.ID}); return err },
		func() error { _, err := service.SetTags(ctx, missingID, []string{one.ID}); return err },
		func() error { _, err := service.SetCategories(ctx, missingID, []string{missingID}); return err },
		func() error { _, err := service.SetTags(ctx, missingID, []string{missingID}); return err },
	} {
		requireLinkError(t, call(), apperror.NotFound)
	}

	// [] clears every link and returns a real empty list.
	cats, err = service.SetCategories(ctx, contentID, []string{})
	if err != nil || cats == nil || len(cats) != 0 {
		t.Fatalf("clear categories: %#v %v", cats, err)
	}
	tags, err = service.SetTags(ctx, contentID, nil)
	if err != nil || tags == nil || len(tags) != 0 {
		t.Fatalf("clear tags: %#v %v", tags, err)
	}
	if n := queryInt(t, ctx, pool, `SELECT count(*) FROM content_categories`) + queryInt(t, ctx, pool, `SELECT count(*) FROM content_tags`); n != 0 {
		t.Fatalf("%d links left after clearing", n)
	}

	// No PUT or GET wrote the contents table, updated_at included.
	if after := tableText(t, ctx, pool, "contents"); after != contentsBefore {
		t.Fatalf("contents changed:\nbefore %s\nafter  %s", contentsBefore, after)
	}
}

// A soft-deleted content is 404 for GET and PUT, also with an unknown reference.
func TestIntegrationContentLinkServiceSoftDeletedContent(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	service := taxonomy.NewContentLinkService(repo)
	contentID := insertContent(t, ctx, pool, "gone")
	category := mustCategory(t, repo, "Go", "go", nil)
	tag := mustTag(t, repo, "Go", "go")
	if _, err := service.SetCategories(ctx, contentID, []string{category.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SetTags(ctx, contentID, []string{tag.ID}); err != nil {
		t.Fatal(err)
	}
	softDeleteContent(t, ctx, pool, contentID)
	linksBefore := tableText(t, ctx, pool, "content_categories") + "#" + tableText(t, ctx, pool, "content_tags")
	contentsBefore := tableText(t, ctx, pool, "contents")

	for _, call := range []func() error{
		func() error { _, err := service.Categories(ctx, contentID); return err },
		func() error { _, err := service.Tags(ctx, contentID); return err },
		func() error { _, err := service.SetCategories(ctx, contentID, []string{category.ID}); return err },
		func() error { _, err := service.SetCategories(ctx, contentID, []string{missingID}); return err },
		func() error { _, err := service.SetCategories(ctx, contentID, []string{}); return err },
		func() error { _, err := service.SetTags(ctx, contentID, []string{tag.ID}); return err },
		func() error { _, err := service.SetTags(ctx, contentID, []string{missingID}); return err },
		func() error { _, err := service.SetTags(ctx, contentID, []string{}); return err },
	} {
		requireLinkError(t, call(), apperror.NotFound)
	}
	if after := tableText(t, ctx, pool, "content_categories") + "#" + tableText(t, ctx, pool, "content_tags"); after != linksBefore {
		t.Fatal("a PUT on a soft-deleted content changed the links")
	}
	if after := tableText(t, ctx, pool, "contents"); after != contentsBefore {
		t.Fatal("a PUT on a soft-deleted content changed contents")
	}
}

// Deleting a category or tag through the existing services removes it from the
// links of the content, which stays readable.
func TestIntegrationContentLinkServiceAfterDeletingTaxonomy(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	links := taxonomy.NewContentLinkService(repo)
	categories := taxonomy.NewCategoryService(repo)
	tagService := taxonomy.NewTagService(repo)
	contentID := insertContent(t, ctx, pool, "kept")
	keepCategory := mustCategory(t, repo, "Keep", "keep", nil)
	dropCategory := mustCategory(t, repo, "Drop", "drop", nil)
	keepTag := mustTag(t, repo, "Keep", "keep")
	dropTag := mustTag(t, repo, "Drop", "drop")
	if _, err := links.SetCategories(ctx, contentID, []string{keepCategory.ID, dropCategory.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := links.SetTags(ctx, contentID, []string{keepTag.ID, dropTag.ID}); err != nil {
		t.Fatal(err)
	}
	contentsBefore := tableText(t, ctx, pool, "contents")

	if err := categories.Delete(ctx, dropCategory.ID); err != nil {
		t.Fatal(err)
	}
	if err := tagService.Delete(ctx, dropTag.ID); err != nil {
		t.Fatal(err)
	}
	gotCategories, err := links.Categories(ctx, contentID)
	if err != nil || !slices.Equal(categoryIDs(gotCategories), []string{keepCategory.ID}) {
		t.Fatalf("categories after delete: %v %v", categoryIDs(gotCategories), err)
	}
	gotTags, err := links.Tags(ctx, contentID)
	if err != nil || !slices.Equal(tagIDs(gotTags), []string{keepTag.ID}) {
		t.Fatalf("tags after delete: %v %v", tagIDs(gotTags), err)
	}
	// The content itself is still there and unchanged.
	if after := tableText(t, ctx, pool, "contents"); after != contentsBefore {
		t.Fatal("deleting taxonomy changed contents")
	}
	if n := queryInt(t, ctx, pool, `SELECT count(*) FROM contents WHERE id = $1::uuid AND deleted_at IS NULL`, contentID); n != 1 {
		t.Fatalf("content is gone: %d", n)
	}
	// A deleted category is now an unknown reference.
	_, err = links.SetCategories(ctx, contentID, []string{dropCategory.ID})
	requireLinkError(t, err, apperror.Validation, apperror.FieldError{Field: "categories", Code: "exists"})
}
