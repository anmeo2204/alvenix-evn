package postgres

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"golang-core/backend/internal/modules/content"
)

func TestContentMediaIntegration(t *testing.T) {
	ctx, pool, repo := newRepo(t)
	addMedia := func(key, visibility, status string) string {
		t.Helper()
		var id string
		err := pool.QueryRow(ctx, `INSERT INTO media(storage_backend,original_key,name,verified_mime,bytes,checksum,kind,visibility,status) VALUES('local',$1,'fixture','image/png',1,'checksum','image',$2,$3) RETURNING id::text`, key, visibility, status).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	public := addMedia("public", "public", "ready")
	private := addMedia("private", "private", "ready")
	processing := addMedia("processing", "public", "processing")
	deleted := addMedia("deleted", "public", "ready")
	if _, err := pool.Exec(ctx, `UPDATE media SET deleted_at=now() WHERE id=$1`, deleted); err != nil {
		t.Fatal(err)
	}
	create := func(slug, body string) content.Content {
		t.Helper()
		c, err := repo.Create(ctx, content.Content{Title: slug, Slug: slug, Body: body, Status: content.StatusDraft})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	refs := func(id string) []content.MediaReference {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		r, err := allMedia(ctx, tx, id)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	unchanged := func(before content.Content, links []content.MediaReference) {
		t.Helper()
		after, err := repo.ByID(ctx, before.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(before, after) || !reflect.DeepEqual(links, refs(before.ID)) {
			t.Fatal("failed write changed content or references")
		}
	}
	body := `<img src="media://` + public + `"> [duplicate](media://` + public + `) https://external.test/image.png`
	c := create("one", body)
	if c.Body != body || len(refs(c.ID)) != 1 || refs(c.ID)[0].Role != "embedded" {
		t.Fatal("embedded create or body preservation")
	}
	structured := []content.MediaReference{{MediaID: public, Role: "attachment", Position: 0}, {MediaID: public, Role: "gallery", Position: 9}, {MediaID: private, Role: "gallery", Position: 2}, {MediaID: public, Role: "featured", Position: 0}}
	got, err := repo.ReplaceMedia(ctx, c.ID, structured)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 || got[0].Role != "featured" || got[1].MediaID != private || got[2].Position != 9 || got[3].Role != "attachment" {
		t.Fatalf("order: %v", got)
	}
	read, err := repo.GetMedia(ctx, c.ID)
	if err != nil || !reflect.DeepEqual(got, read) {
		t.Fatalf("GET: %v %v", read, err)
	}
	other := create("two", "")
	if _, err = repo.ReplaceMedia(ctx, other.ID, []content.MediaReference{{MediaID: public, Role: "featured", Position: 0}}); err != nil {
		t.Fatal("shared media", err)
	}
	for _, id := range []string{private, processing} {
		_, err = repo.Create(ctx, content.Content{Title: "invalid publication", Slug: "invalid-publication", Body: "media://" + id, Status: content.StatusPublished})
		if !errors.Is(err, content.ErrMediaUnavailable) {
			t.Fatalf("published create: %v", err)
		}
		var n int
		if err = pool.QueryRow(ctx, `SELECT count(*) FROM contents WHERE slug='invalid-publication'`).Scan(&n); err != nil || n != 0 {
			t.Fatal("published create did not roll back", err)
		}
	}
	before := c
	links := refs(c.ID)
	if _, err = repo.ReplaceMedia(ctx, c.ID, []content.MediaReference{{MediaID: public, Role: "featured", Position: 0}, {MediaID: private, Role: "featured", Position: 1}}); err == nil {
		t.Fatal("accepted second featured")
	}
	unchanged(before, links)
	for _, id := range []string{deleted, "99999999-9999-4999-8999-999999999999"} {
		if _, err = repo.ReplaceMedia(ctx, c.ID, []content.MediaReference{{MediaID: id, Role: "gallery", Position: 0}}); !errors.Is(err, content.ErrMediaNotFound) {
			t.Fatalf("bad link %v", err)
		}
		unchanged(before, links)
		b := "media://" + id
		if _, err = repo.Update(ctx, c.ID, content.UpdateParams{Body: &b}); !errors.Is(err, content.ErrMediaNotFound) {
			t.Fatalf("bad token %v", err)
		}
		unchanged(before, links)
		if _, err = repo.Create(ctx, content.Content{Title: "bad", Slug: "bad-create", Body: b, Status: content.StatusDraft}); !errors.Is(err, content.ErrMediaNotFound) {
			t.Fatalf("bad create %v", err)
		}
		var n int
		if err = pool.QueryRow(ctx, `SELECT count(*) FROM contents WHERE slug='bad-create'`).Scan(&n); err != nil || n != 0 {
			t.Fatal("create rollback", err)
		}
	}
	malformed := "media://bad"
	if _, err = repo.Update(ctx, c.ID, content.UpdateParams{Body: &malformed}); err == nil {
		t.Fatal("accepted malformed token")
	}
	unchanged(before, links)
	for _, id := range []string{private, processing} {
		if _, err = repo.ReplaceMedia(ctx, c.ID, []content.MediaReference{{MediaID: id, Role: "gallery", Position: 0}}); err != nil {
			t.Fatal(err)
		}
		before, _ = repo.ByID(ctx, c.ID)
		links = refs(c.ID)
		if _, err = repo.Publish(ctx, c.ID); !errors.Is(err, content.ErrMediaUnavailable) {
			t.Fatal(err)
		}
		unchanged(before, links)
		if _, err = repo.Schedule(ctx, c.ID, time.Now().Add(time.Hour)); !errors.Is(err, content.ErrMediaUnavailable) {
			t.Fatal(err)
		}
		unchanged(before, links)
	}
	replacement := "media://" + private
	c, err = repo.Update(ctx, c.ID, content.UpdateParams{Body: &replacement})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range refs(c.ID) {
		if r.Role == "embedded" {
			found = true
			if r.MediaID != private {
				t.Fatal("stale embedded")
			}
		}
	}
	if !found {
		t.Fatal("missing embedded")
	}
	external := "https://example.test/media://00000000-0000-4000-8000-000000000001"
	externalContent := create("external-managed-path", external)
	if externalContent.Body != external || len(refs(externalContent.ID)) != 0 {
		t.Fatal("external URL created managed references or changed body")
	}
	c, err = repo.Update(ctx, c.ID, content.UpdateParams{Body: &external})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range refs(c.ID) {
		if r.Role == "embedded" {
			t.Fatal("stale embedded after removal")
		}
	}
	if _, err = repo.ReplaceMedia(ctx, c.ID, []content.MediaReference{{MediaID: public, Role: "featured", Position: 0}}); err != nil {
		t.Fatal(err)
	}
	c, err = repo.Publish(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	before = c
	links = refs(c.ID)
	for _, id := range []string{private, processing} {
		if _, err = repo.ReplaceMedia(ctx, c.ID, []content.MediaReference{{MediaID: id, Role: "gallery", Position: 0}}); !errors.Is(err, content.ErrMediaUnavailable) {
			t.Fatal(err)
		}
		unchanged(before, links)
		b := "media://" + id
		if _, err = repo.Update(ctx, c.ID, content.UpdateParams{Body: &b}); !errors.Is(err, content.ErrMediaUnavailable) {
			t.Fatal(err)
		}
		unchanged(before, links)
	}
	if _, err = pool.Exec(ctx, `UPDATE media SET status='processing' WHERE id=$1`, public); err != nil {
		t.Fatal(err)
	}
	title := "changed"
	if _, err = repo.Update(ctx, c.ID, content.UpdateParams{Title: &title}); !errors.Is(err, content.ErrMediaUnavailable) {
		t.Fatal(err)
	}
	unchanged(before, links)
	if err = repo.Delete(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.GetMedia(ctx, c.ID); !errors.Is(err, content.ErrNotFound) {
		t.Fatal(err)
	}
	if _, err = repo.ReplaceMedia(ctx, c.ID, nil); !errors.Is(err, content.ErrNotFound) {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(links, refs(c.ID)) {
		t.Fatal("soft delete removed audit rows")
	}
}
