package postgres

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"golang-core/backend/internal/modules/taxonomy"
)

const raceIterations = 25

// TestIntegrationConcurrentReparent: two transactions move A under B and B
// under A at the same instant. The advisory lock serializes them, so exactly
// one succeeds, the other gets ErrCycle and no cycle remains.
func TestIntegrationConcurrentReparent(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	warmPool(t, ctx, pool, 4)
	under := func(id, parent string) func() error {
		return func() error {
			_, err := repo.UpdateCategory(ctx, id, taxonomy.CategoryUpdate{Parent: taxonomy.ParentChange{Set: true, ID: &parent}})
			return err
		}
	}

	for i := range raceIterations {
		a := mustCategory(t, repo, "A", fmt.Sprintf("a-%d", i), nil)
		b := mustCategory(t, repo, "B", fmt.Sprintf("b-%d", i), nil)
		errs := runTogether(under(a.ID, b.ID), under(b.ID, a.ID))

		succeeded, cycles := 0, 0
		for _, err := range errs {
			switch {
			case err == nil:
				succeeded++
			case errors.Is(err, taxonomy.ErrCycle):
				cycles++
			default:
				t.Fatalf("iteration %d: unexpected error %v", i, err)
			}
		}
		if succeeded != 1 || cycles != 1 {
			t.Fatalf("iteration %d: %d succeeded, %d ErrCycle (%v)", i, succeeded, cycles, errs)
		}
		requireNoCycle(t, repo)
		gotA, _ := repo.CategoryByID(ctx, a.ID)
		gotB, _ := repo.CategoryByID(ctx, b.ID)
		if (gotA.ParentID == nil) == (gotB.ParentID == nil) {
			t.Fatalf("iteration %d: exactly one of A and B must have a parent (%+v, %+v)", i, gotA, gotB)
		}
	}

	// Three categories in a ring: A under B, B under C, C under A. Whatever the
	// order, two moves succeed and the one that would close the ring is refused.
	for i := range raceIterations {
		a := mustCategory(t, repo, "A", fmt.Sprintf("ring-a-%d", i), nil)
		b := mustCategory(t, repo, "B", fmt.Sprintf("ring-b-%d", i), nil)
		c := mustCategory(t, repo, "C", fmt.Sprintf("ring-c-%d", i), nil)
		errs := runTogether(under(a.ID, b.ID), under(b.ID, c.ID), under(c.ID, a.ID))
		succeeded, cycles := 0, 0
		for _, err := range errs {
			switch {
			case err == nil:
				succeeded++
			case errors.Is(err, taxonomy.ErrCycle):
				cycles++
			default:
				t.Fatalf("ring iteration %d: unexpected error %v", i, err)
			}
		}
		if succeeded != 2 || cycles != 1 {
			t.Fatalf("ring iteration %d: %d succeeded, %d ErrCycle (%v)", i, succeeded, cycles, errs)
		}
		requireNoCycle(t, repo)
	}
}

// TestIntegrationConcurrentCreateChildAndDeleteParent: creating a child under P
// races with deleting P. Only two outcomes are allowed: the child exists and the
// delete is refused with ErrCategoryHasChildren, or P is gone and the create is
// refused with ErrParentNotFound. Never an orphan, never another error.
func TestIntegrationConcurrentCreateChildAndDeleteParent(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	warmPool(t, ctx, pool, 4)

	created, deleted := 0, 0
	for i := range raceIterations {
		parent := mustCategory(t, repo, "P", fmt.Sprintf("p-%d", i), nil)
		childSlug := fmt.Sprintf("child-%d", i)
		var child taxonomy.Category
		errs := runTogether(
			func() (err error) {
				child, err = repo.CreateCategory(ctx, taxonomy.Category{Name: "Child", Slug: childSlug, ParentID: &parent.ID})
				return err
			},
			func() error { return repo.DeleteCategory(ctx, parent.ID) },
		)
		createErr, deleteErr := errs[0], errs[1]

		_, parentErr := repo.CategoryByID(ctx, parent.ID)
		switch {
		case createErr == nil && errors.Is(deleteErr, taxonomy.ErrCategoryHasChildren):
			created++
			if parentErr != nil {
				t.Fatalf("iteration %d: parent missing although the delete was refused: %v", i, parentErr)
			}
			got, err := repo.CategoryByID(ctx, child.ID)
			if err != nil || got.ParentID == nil || *got.ParentID != parent.ID {
				t.Fatalf("iteration %d: child = %+v, %v", i, got, err)
			}
		case deleteErr == nil && errors.Is(createErr, taxonomy.ErrParentNotFound):
			deleted++
			if !errors.Is(parentErr, taxonomy.ErrCategoryNotFound) {
				t.Fatalf("iteration %d: parent still exists after a successful delete: %v", i, parentErr)
			}
			if n := queryInt(t, ctx, pool, `SELECT count(*) FROM categories WHERE slug = $1`, childSlug); n != 0 {
				t.Fatalf("iteration %d: a child exists although its create failed", i)
			}
		default:
			t.Fatalf("iteration %d: create = %v, delete = %v", i, createErr, deleteErr)
		}
		if n := queryInt(t, ctx, pool, `SELECT count(*) FROM categories c WHERE c.parent_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM categories p WHERE p.id = c.parent_id)`); n != 0 {
			t.Fatalf("iteration %d: %d orphan categories", i, n)
		}
	}
	t.Logf("child created and delete refused: %d, parent deleted and create refused: %d", created, deleted)
}

// TestIntegrationConcurrentReplaceLinksAndDeleteReferenced: replacing the links
// of a content with a list that holds category (or tag) X races with deleting X.
// The replace either succeeds and the cascade then removes its link to X, or it
// reports the reference as missing and keeps the old links. No other error, no
// dangling link.
func TestIntegrationConcurrentReplaceLinksAndDeleteReferenced(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	warmPool(t, ctx, pool, 4)

	dangling := func() int {
		return queryInt(t, ctx, pool, `SELECT (SELECT count(*) FROM content_categories cc WHERE NOT EXISTS (SELECT 1 FROM categories c WHERE c.id = cc.category_id))
			+ (SELECT count(*) FROM content_tags ct WHERE NOT EXISTS (SELECT 1 FROM tags t WHERE t.id = ct.tag_id))`)
	}

	t.Run("categories", func(t *testing.T) {
		replaced, refused := 0, 0
		for i := range raceIterations {
			content := insertContent(t, ctx, pool, fmt.Sprintf("post-c-%d", i))
			keep := mustCategory(t, repo, "Keep", fmt.Sprintf("keep-%d", i), nil)
			doomed := mustCategory(t, repo, "Doomed", fmt.Sprintf("doomed-%d", i), nil)
			old := mustCategory(t, repo, "Old", fmt.Sprintf("old-%d", i), nil)
			if _, err := repo.ReplaceContentCategories(ctx, content, []string{old.ID}); err != nil {
				t.Fatal(err)
			}
			var result []taxonomy.Category
			errs := runTogether(
				func() (err error) {
					result, err = repo.ReplaceContentCategories(ctx, content, []string{keep.ID, doomed.ID})
					return err
				},
				func() error { return repo.DeleteCategory(ctx, doomed.ID) },
			)
			replaceErr, deleteErr := errs[0], errs[1]
			if deleteErr != nil {
				t.Fatalf("iteration %d: delete = %v", i, deleteErr)
			}
			links, err := repo.CategoriesOfContent(ctx, content)
			if err != nil {
				t.Fatalf("iteration %d: read links: %v", i, err)
			}
			switch {
			case replaceErr == nil:
				replaced++
				// The cascade removed the link to the deleted category.
				if !slices.Equal(categoryIDs(links), []string{keep.ID}) {
					t.Fatalf("iteration %d: links = %v, want only the kept category", i, categoryIDs(links))
				}
				if len(result) != 1 && len(result) != 2 {
					t.Fatalf("iteration %d: replace returned %d categories", i, len(result))
				}
			case errors.Is(replaceErr, taxonomy.ErrCategoryRefNotFound):
				refused++
				if !slices.Equal(categoryIDs(links), []string{old.ID}) {
					t.Fatalf("iteration %d: links = %v, want the old link only", i, categoryIDs(links))
				}
			default:
				t.Fatalf("iteration %d: replace = %v", i, replaceErr)
			}
			if n := dangling(); n != 0 {
				t.Fatalf("iteration %d: %d dangling links", i, n)
			}
			if n := queryInt(t, ctx, pool, `SELECT count(*) FROM content_categories WHERE category_id = $1::uuid`, doomed.ID); n != 0 {
				t.Fatalf("iteration %d: %d links to the deleted category", i, n)
			}
		}
		t.Logf("replace succeeded: %d, reference reported missing: %d", replaced, refused)
	})

	t.Run("tags", func(t *testing.T) {
		replaced, refused := 0, 0
		for i := range raceIterations {
			content := insertContent(t, ctx, pool, fmt.Sprintf("post-t-%d", i))
			keep := mustTag(t, repo, "Keep", fmt.Sprintf("keep-%d", i))
			doomed := mustTag(t, repo, "Doomed", fmt.Sprintf("doomed-%d", i))
			old := mustTag(t, repo, "Old", fmt.Sprintf("old-%d", i))
			if _, err := repo.ReplaceContentTags(ctx, content, []string{old.ID}); err != nil {
				t.Fatal(err)
			}
			errs := runTogether(
				func() error {
					_, err := repo.ReplaceContentTags(ctx, content, []string{keep.ID, doomed.ID})
					return err
				},
				func() error { return repo.DeleteTag(ctx, doomed.ID) },
			)
			replaceErr, deleteErr := errs[0], errs[1]
			if deleteErr != nil {
				t.Fatalf("iteration %d: delete = %v", i, deleteErr)
			}
			links, err := repo.TagsOfContent(ctx, content)
			if err != nil {
				t.Fatalf("iteration %d: read links: %v", i, err)
			}
			switch {
			case replaceErr == nil:
				replaced++
				if !slices.Equal(tagIDs(links), []string{keep.ID}) {
					t.Fatalf("iteration %d: links = %v, want only the kept tag", i, tagIDs(links))
				}
			case errors.Is(replaceErr, taxonomy.ErrTagRefNotFound):
				refused++
				if !slices.Equal(tagIDs(links), []string{old.ID}) {
					t.Fatalf("iteration %d: links = %v, want the old link only", i, tagIDs(links))
				}
			default:
				t.Fatalf("iteration %d: replace = %v", i, replaceErr)
			}
			if n := dangling(); n != 0 {
				t.Fatalf("iteration %d: %d dangling links", i, n)
			}
		}
		t.Logf("replace succeeded: %d, reference reported missing: %d", replaced, refused)
	})
}

// TestIntegrationConcurrentReplaceLinksAndSoftDeleteContent: a soft delete that
// races with a replace never leaves the replace with a half-applied result: the
// replace either wins (and the links are those of the new list) or reports the
// content as missing and keeps the old links.
func TestIntegrationConcurrentReplaceLinksAndSoftDeleteContent(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	warmPool(t, ctx, pool, 4)
	for i := range raceIterations {
		content := insertContent(t, ctx, pool, fmt.Sprintf("post-%d", i))
		old := mustCategory(t, repo, "Old", fmt.Sprintf("old-%d", i), nil)
		next := mustCategory(t, repo, "Next", fmt.Sprintf("next-%d", i), nil)
		if _, err := repo.ReplaceContentCategories(ctx, content, []string{old.ID}); err != nil {
			t.Fatal(err)
		}
		errs := runTogether(
			func() error {
				_, err := repo.ReplaceContentCategories(ctx, content, []string{next.ID})
				return err
			},
			func() error {
				_, err := pool.Exec(ctx, `UPDATE contents SET deleted_at = now() WHERE id = $1::uuid`, content)
				return err
			},
		)
		if errs[1] != nil {
			t.Fatalf("iteration %d: soft delete = %v", i, errs[1])
		}
		linked := queryString(t, ctx, pool, `SELECT string_agg(category_id::text, ',') FROM content_categories WHERE content_id = $1::uuid`, content)
		switch {
		case errs[0] == nil:
			if linked != next.ID {
				t.Fatalf("iteration %d: links = %s, want the new list", i, linked)
			}
		case errors.Is(errs[0], taxonomy.ErrContentNotFound):
			if linked != old.ID {
				t.Fatalf("iteration %d: links = %s, want the old link", i, linked)
			}
		default:
			t.Fatalf("iteration %d: replace = %v", i, errs[0])
		}
	}
}
