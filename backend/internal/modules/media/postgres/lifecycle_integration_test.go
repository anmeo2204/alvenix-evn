package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang-core/backend/internal/modules/media"
	"golang-core/backend/internal/modules/media/local"
	"golang-core/backend/internal/modules/media/s3store"
)

type failDeleteStore struct {
	media.Storage
	failing bool
}

func (s *failDeleteStore) Delete(ctx context.Context, key string) error {
	if s.failing {
		return errors.New("storage unavailable")
	}
	return s.Storage.Delete(ctx, key)
}

// Runs only through TestIntentRepositoryIntegration's local test database and
// random schema. It deliberately uses persisted backend/key metadata.
func lifecycleIntegration(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	store, e := local.New(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	failing := &failDeleteStore{Storage: store}
	lib := media.NewLibrary(New(pool), media.Registry{"local": failing})
	auditKey := func(key string) error {
		t.Helper()
		objects, e := New(pool).AuditObjects(ctx, 1000, 0)
		if e != nil {
			t.Fatal(e)
		}
		for offset, o := range objects {
			if o.Media.Key == key {
				checked, err := media.Audit(ctx, New(pool), media.Registry{"local": store}, 1, offset)
				if checked != 1 {
					t.Fatal("audit did not check selected key", key, checked)
				}
				return err
			}
		}
		t.Fatal("persisted audit key missing", key)
		return nil
	}
	sum := func(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
	add := func(id, key, kind, status string) {
		t.Helper()
		b := []byte("object-" + key)
		if e := store.PutCreate(ctx, key, bytes.NewReader(b), int64(len(b))); e != nil {
			t.Fatal(e)
		}
		_, e := pool.Exec(ctx, `INSERT INTO media(id,storage_backend,original_key,name,verified_mime,bytes,checksum,kind,visibility,status) VALUES($1,'local',$2,'file.txt','text/plain',$3,$4,$5,'public',$6)`, id, key, len(b), sum(b), kind, status)
		if e != nil {
			t.Fatal(e)
		}
	}
	id := "50000000-0000-4000-8000-000000000001"
	add(id, id, "document", "ready")
	listed := func(id string) (int, bool) {
		t.Helper()
		items, total, e := New(pool).ListMedia(ctx, media.Filter{Page: 1, PerPage: 100})
		if e != nil {
			t.Fatal(e)
		}
		for _, item := range items {
			if item.ID == id {
				return total, true
			}
		}
		return total, false
	}
	beforeTotal, found := listed(id)
	if !found {
		t.Fatal("live Media missing from ordinary list")
	}
	for _, slug := range []string{"ref-draft", "ref-published"} {
		var contentID string
		status := "draft"
		if slug == "ref-published" {
			status = "published"
		}
		if e := pool.QueryRow(ctx, `INSERT INTO contents(title,slug,status,published_at) VALUES('ref',$1,$2,CASE WHEN $2='published' THEN now() ELSE NULL END) RETURNING id::text`, slug, status).Scan(&contentID); e != nil {
			t.Fatal(e)
		}
		if _, e := pool.Exec(ctx, `INSERT INTO content_media(content_id,media_id,role) VALUES($1,$2,'attachment')`, contentID, id); e != nil {
			t.Fatal(e)
		}
	}
	if e := lib.Delete(ctx, id); e == nil {
		t.Fatal("live Content reference did not block delete")
	}
	if _, e := New(pool).SetVisibility(ctx, id, false); e == nil {
		t.Fatal("published Content allowed public-to-private")
	}
	if _, e := pool.Exec(ctx, `UPDATE contents SET deleted_at=clock_timestamp() WHERE slug='ref-published'`); e != nil {
		t.Fatal(e)
	}
	if _, e := New(pool).SetVisibility(ctx, id, false); e != nil {
		t.Fatal("draft should allow unpublish", e)
	}
	if e := lib.Delete(ctx, id); e == nil {
		t.Fatal("draft reference did not block delete")
	}
	if _, e := pool.Exec(ctx, `UPDATE contents SET deleted_at=clock_timestamp() WHERE slug LIKE 'ref-%'`); e != nil {
		t.Fatal(e)
	}
	if e := lib.Delete(ctx, id); e != nil {
		t.Fatal(e)
	}
	if _, e := lib.Get(ctx, id); e == nil {
		t.Fatal("deleted Media visible")
	}
	if _, e := New(pool).Delivery(ctx, id, "", true); e == nil {
		t.Fatal("deleted Media delivered")
	}
	if total, found := listed(id); found || total != beforeTotal-1 {
		t.Fatal("deleted Media still in ordinary list", total, found)
	}
	var deadlineOK bool
	if e := pool.QueryRow(ctx, `SELECT retention_until-deleted_at BETWEEN interval '29 days 23 hours' AND interval '30 days 1 hour' FROM media WHERE id=$1`, id).Scan(&deadlineOK); e != nil || !deadlineOK {
		t.Fatal("retention not set", e)
	}
	m, e := lib.Restore(ctx, id)
	if e != nil || m.Visibility != "private" {
		t.Fatal("restore failed", e, m.Visibility)
	}
	if total, found := listed(id); !found || total != beforeTotal {
		t.Fatal("restored Media missing from ordinary list", total, found)
	}
	if e := lib.Delete(ctx, id); e != nil {
		t.Fatal(e)
	}
	if _, e := pool.Exec(ctx, `UPDATE media SET retention_until=clock_timestamp()-interval '1 second' WHERE id=$1`, id); e != nil {
		t.Fatal(e)
	}
	if _, e := lib.Restore(ctx, id); e == nil {
		t.Fatal("expired Media restored")
	}
	// Simulate a historical or externally written live link to a due
	// tombstone: purge must still recheck references before storage I/O.
	if _, e := pool.Exec(ctx, `UPDATE contents SET deleted_at=NULL WHERE slug='ref-draft'`); e != nil {
		t.Fatal(e)
	}
	if n, e := lib.Purge(ctx, 10); n != 0 || e != nil {
		t.Fatal("referenced Media purged", n, e)
	}
	if _, e := pool.Exec(ctx, `UPDATE contents SET deleted_at=clock_timestamp() WHERE slug='ref-draft'`); e != nil {
		t.Fatal(e)
	}
	failing.failing = true
	if n, e := lib.Purge(ctx, 10); n != 0 || e == nil {
		t.Fatal("failed delete claimed purge", n, e)
	}
	var purged bool
	if e := pool.QueryRow(ctx, `SELECT purged_at IS NOT NULL FROM media WHERE id=$1`, id).Scan(&purged); e != nil || purged {
		t.Fatal("false purge marker", e)
	}
	failing.failing = false
	if n, e := lib.Purge(ctx, 10); n != 1 || e != nil {
		t.Fatal("retry failed", n, e)
	}
	if e := pool.QueryRow(ctx, `SELECT purged_at IS NOT NULL FROM media WHERE id=$1`, id).Scan(&purged); e != nil || !purged {
		t.Fatal("missing purge marker", e)
	}
	if _, e := lib.Restore(ctx, id); e == nil {
		t.Fatal("purged Media restored")
	}
	// Reappearing bytes after a successful purge are divergence, never a
	// reason to rewrite the durable purge marker.
	var beforePurgeAt time.Time
	if e := pool.QueryRow(ctx, `SELECT purged_at FROM media WHERE id=$1`, id).Scan(&beforePurgeAt); e != nil {
		t.Fatal(e)
	}
	reappeared := []byte("object-" + id)
	if e := store.PutCreate(ctx, id, bytes.NewReader(reappeared), int64(len(reappeared))); e != nil {
		t.Fatal(e)
	}
	if e := auditKey(id); e == nil {
		t.Fatal("reappeared purged object not reported")
	}
	var afterPurgeAt time.Time
	if e := pool.QueryRow(ctx, `SELECT purged_at FROM media WHERE id=$1`, id).Scan(&afterPurgeAt); e != nil || !afterPurgeAt.Equal(beforePurgeAt) {
		t.Fatal("audit rewrote purge marker", e)
	}
	if e := store.Delete(ctx, id); e != nil {
		t.Fatal(e)
	}
	// A missing original blocks restore while retention remains valid.
	id2 := "50000000-0000-4000-8000-000000000002"
	key2 := id2
	add(id2, key2, "document", "ready")
	if e := lib.Delete(ctx, id2); e != nil {
		t.Fatal(e)
	}
	if e := store.Delete(ctx, key2); e != nil {
		t.Fatal(e)
	}
	if _, e := lib.Restore(ctx, id2); e == nil {
		t.Fatal("missing bytes restored")
	}
	if e := auditKey(key2); e == nil {
		t.Fatal("missing unpurged object not reported")
	}
	if e := pool.QueryRow(ctx, `SELECT purged_at IS NOT NULL FROM media WHERE id=$1`, id2).Scan(&purged); e != nil || purged {
		t.Fatal("audit claimed missing object purged", e)
	}
	// The due scan excludes future tombstones; a valid job lease also fences
	// cleanup even if metadata is already due.
	if _, e := pool.Exec(ctx, `UPDATE media SET retention_until=clock_timestamp()+interval '1 day' WHERE id=$1`, id2); e != nil {
		t.Fatal(e)
	}
	if n, e := lib.Purge(ctx, 10); n != 0 || e != nil {
		t.Fatal("future tombstone purged", n, e)
	}
	id3 := "50000000-0000-4000-8000-000000000003"
	add(id3, id3, "image", "processing")
	if e := lib.Delete(ctx, id3); e != nil {
		t.Fatal(e)
	}
	if _, e := pool.Exec(ctx, `UPDATE media SET retention_until=clock_timestamp()-interval '1 second' WHERE id=$1`, id3); e != nil {
		t.Fatal(e)
	}
	if _, e := pool.Exec(ctx, `INSERT INTO media_jobs(media_id,job_type,status,lease_until,claim_token) VALUES($1,'image-v1','running',clock_timestamp()+interval '1 hour',gen_random_uuid())`, id3); e != nil {
		t.Fatal(e)
	}
	if n, e := lib.Purge(ctx, 10); n != 0 || e != nil {
		t.Fatal("leased Media purged", n, e)
	}
	if _, e := pool.Exec(ctx, `UPDATE media_jobs SET lease_until=clock_timestamp()-interval '1 second' WHERE media_id=$1`, id3); e != nil {
		t.Fatal(e)
	}
	if n, e := lib.Purge(ctx, 10); n != 1 || e != nil {
		t.Fatal("expired lease not retried", n, e)
	}
	// Published variants are restored and purged by their own persisted keys.
	id4 := "50000000-0000-4000-8000-000000000004"
	add(id4, id4, "image", "ready")
	keys := []string{"60000000-0000-4000-8000-000000000001", "60000000-0000-4000-8000-000000000002", "60000000-0000-4000-8000-000000000003"}
	for i, name := range []string{"thumbnail-v1", "resize-v1", "webp-v1"} {
		b := []byte(name)
		if e := store.PutCreate(ctx, keys[i], bytes.NewReader(b), int64(len(b))); e != nil {
			t.Fatal(e)
		}
		if _, e := pool.Exec(ctx, `INSERT INTO media_variants(media_id,variant_key,storage_backend,storage_key,verified_mime,bytes,checksum) VALUES($1,$2,'local',$3,'image/png',$4,$5)`, id4, name, keys[i], len(b), sum(b)); e != nil {
			t.Fatal(e)
		}
	}
	if e := lib.Delete(ctx, id4); e != nil {
		t.Fatal(e)
	}
	if _, e := lib.Restore(ctx, id4); e != nil {
		t.Fatal("published variants not restored", e)
	}
	if e := lib.Delete(ctx, id4); e != nil {
		t.Fatal(e)
	}
	if _, e := pool.Exec(ctx, `UPDATE media SET retention_until=clock_timestamp()-interval '1 second' WHERE id=$1`, id4); e != nil {
		t.Fatal(e)
	}
	if n, e := lib.Purge(ctx, 10); n != 1 || e != nil {
		t.Fatal("published variants not purged", n, e)
	}
	for _, key := range append(keys, id4) {
		if present, e := store.Exists(ctx, key); e != nil || present {
			t.Fatal("persisted key remains", key, e)
		}
	}
	t.Run("Local to S3 default preserves old backend", func(t *testing.T) {
		oldID := "50000000-0000-4000-8000-000000000005"
		add(oldID, oldID, "document", "ready")
		if e := lib.Delete(ctx, oldID); e != nil {
			t.Fatal(e)
		}
		var mu sync.Mutex
		objects := map[string][]byte{}
		puts := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			if r.Header.Get("Authorization") == "" || r.Header.Get("x-amz-acl") != "" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			key := r.URL.Path
			switch r.Method {
			case http.MethodPut:
				if r.Header.Get("If-None-Match") != "*" {
					t.Error("S3 create was not conditional")
				}
				if _, exists := objects[key]; exists {
					w.WriteHeader(http.StatusPreconditionFailed)
					return
				}
				b, e := io.ReadAll(r.Body)
				if e != nil {
					t.Error(e)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				objects[key] = b
				puts++
			case http.MethodGet:
				b, exists := objects[key]
				if !exists {
					http.NotFound(w, r)
					return
				}
				_, _ = w.Write(b)
			case http.MethodHead:
				if _, exists := objects[key]; !exists {
					w.WriteHeader(http.StatusNotFound)
				}
			case http.MethodDelete:
				delete(objects, key)
				w.WriteHeader(http.StatusNoContent)
			default:
				w.WriteHeader(http.StatusMethodNotAllowed)
			}
		}))
		defer server.Close()
		newStore := s3store.New(server.URL, "test-region", "private-bucket", "fixture-access", "fixture-secret")
		registry := media.Registry{"local": store, "s3": newStore}
		upload, e := media.NewService(New(pool), registry, "s3", t.TempDir())
		if e != nil {
			t.Fatal(e)
		}
		defer upload.Close()
		fresh, e := upload.Upload(ctx, "new.txt", "text/plain", bytes.NewReader([]byte("fresh")), nil)
		if e != nil || fresh.Backend != "s3" {
			t.Fatal("new default not persisted", e)
		}
		mu.Lock()
		stored := bytes.Equal(objects["/private-bucket/"+fresh.Key], []byte("fresh"))
		putCount := puts
		mu.Unlock()
		if !stored || putCount != 1 {
			t.Fatal("new upload did not use signed S3 adapter")
		}
		oldLib := media.NewLibrary(New(pool), registry)
		if m, e := oldLib.Restore(ctx, oldID); e != nil || m.Backend != "local" {
			t.Fatal("old backend lost", e)
		}
		m, reader, e := oldLib.Open(ctx, oldID, "", false)
		if e != nil {
			t.Fatal("old Local delivery failed", e)
		}
		data, readErr := io.ReadAll(reader)
		closeErr := reader.Close()
		if readErr != nil || closeErr != nil || m.Backend != "local" || !bytes.Equal(data, []byte("object-"+oldID)) {
			t.Fatal("old Local bytes not delivered", readErr, closeErr)
		}
	})
	// A previous pass may have deleted bytes before an unacknowledged DB
	// commit. Retrying an already absent exact key must finish the purge.
	if _, e := pool.Exec(ctx, `UPDATE media SET retention_until=clock_timestamp()-interval '1 second' WHERE id=$1`, id2); e != nil {
		t.Fatal(e)
	}
	if n, e := lib.Purge(ctx, 10); n != 1 || e != nil {
		t.Fatal("absent-key retry failed", n, e)
	}
	t.Run("database failure after upload recovers exact intent", func(t *testing.T) {
		if _, e := pool.Exec(ctx, `CREATE FUNCTION reject_media_finalization() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.name='fail.txt' THEN RAISE EXCEPTION 'injected'; END IF; RETURN NEW; END; $$`); e != nil {
			t.Fatal(e)
		}
		if _, e := pool.Exec(ctx, `CREATE TRIGGER reject_media_finalization BEFORE INSERT ON media FOR EACH ROW EXECUTE FUNCTION reject_media_finalization()`); e != nil {
			t.Fatal(e)
		}
		defer pool.Exec(ctx, `DROP TRIGGER reject_media_finalization ON media`)
		upload, e := media.NewService(New(pool), media.Registry{"local": store}, "local", t.TempDir())
		if e != nil {
			t.Fatal(e)
		}
		defer upload.Close()
		if _, e := upload.Upload(ctx, "fail.txt", "text/plain", bytes.NewReader([]byte("failure")), nil); e == nil {
			t.Fatal("DB failure acknowledged upload")
		}
		var key string
		if e := pool.QueryRow(ctx, `UPDATE media_upload_intents SET deadline=clock_timestamp()-interval '1 second' WHERE name='fail.txt' RETURNING original_key`).Scan(&key); e != nil {
			t.Fatal(e)
		}
		if present, e := store.Exists(ctx, key); e != nil || !present {
			t.Fatal("upload did not reach storage", e)
		}
		if n, e := upload.Recover(ctx, 10); n != 1 || e != nil {
			t.Fatal("intent recovery failed", n, e)
		}
		if present, e := store.Exists(ctx, key); e != nil || present {
			t.Fatal("orphan remains", e)
		}
	})
}

// purgeNowIntegration covers the operator purge: it ignores retention but keeps
// the live-Content guard, and lists deleted Media and safe variant metadata.
func purgeNowIntegration(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	store, e := local.New(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	repo := New(pool)
	lib := media.NewLibrary(repo, media.Registry{"local": store})
	id := "50000000-0000-4000-8000-0000000000a1"
	variantKey := "50000000-0000-4000-8000-0000000000a2"
	b := []byte("purge-now")
	h := sha256.Sum256(b)
	if e := store.PutCreate(ctx, id, bytes.NewReader(b), int64(len(b))); e != nil {
		t.Fatal(e)
	}
	if _, e := pool.Exec(ctx, `INSERT INTO media(id,storage_backend,original_key,name,verified_mime,bytes,checksum,kind,visibility,status) VALUES($1,'local',$2,'p.png','image/png',$3,$4,'image','private','ready')`, id, id, len(b), hex.EncodeToString(h[:])); e != nil {
		t.Fatal(e)
	}
	if _, e := pool.Exec(ctx, `INSERT INTO media_variants(media_id,variant_key,storage_backend,storage_key,verified_mime,bytes,checksum) VALUES($1,'webp-v1','local',$2,'image/webp',3,'x')`, id, variantKey); e != nil {
		t.Fatal(e)
	}
	if v, e := lib.Variants(ctx, id); e != nil || len(v) != 1 || v[0].Variant != "webp-v1" || v[0].MIME != "image/webp" {
		t.Fatal("variants", v, e)
	}
	if e := lib.PurgeNow(ctx, id); e == nil {
		t.Fatal("live Media purged")
	}
	var contentID string
	if e := pool.QueryRow(ctx, `INSERT INTO contents(title,slug,status) VALUES('pn','purge-now-ref','draft') RETURNING id::text`).Scan(&contentID); e != nil {
		t.Fatal(e)
	}
	if e := lib.Delete(ctx, id); e != nil {
		t.Fatal(e)
	}
	if _, e := lib.Variants(ctx, id); e == nil {
		t.Fatal("variants of deleted Media listed")
	}
	if _, _, e := repo.ListDeleted(ctx, 1, 100); e != nil {
		t.Fatal(e)
	}
	page, e := lib.ListDeleted(ctx, 1, 100)
	found := false
	for _, m := range page.Items {
		found = found || (m.ID == id && m.RetentionUntil != nil)
	}
	if e != nil || !found {
		t.Fatal("deleted Media missing from trash", e)
	}
	if _, e := pool.Exec(ctx, `INSERT INTO content_media(content_id,media_id,role) VALUES($1,$2,'attachment')`, contentID, id); e != nil {
		t.Fatal(e)
	}
	if e := lib.PurgeNow(ctx, id); e == nil {
		t.Fatal("referenced Media purged")
	}
	if _, e := pool.Exec(ctx, `DELETE FROM content_media WHERE media_id=$1`, id); e != nil {
		t.Fatal(e)
	}
	// Retention is still in the future: the worker skips it, PurgeNow does not.
	if e := store.PutCreate(ctx, variantKey, bytes.NewReader([]byte("abc")), 3); e != nil {
		t.Fatal(e)
	}
	if e := lib.PurgeNow(ctx, id); e != nil {
		t.Fatal("purge now failed", e)
	}
	var purged bool
	if e := pool.QueryRow(ctx, `SELECT purged_at IS NOT NULL FROM media WHERE id=$1`, id).Scan(&purged); e != nil || !purged {
		t.Fatal("purge marker missing", e)
	}
	for _, key := range []string{id, variantKey} {
		if present, _ := store.Exists(ctx, key); present {
			t.Fatal("object still stored", key)
		}
	}
	if e := lib.PurgeNow(ctx, id); e == nil {
		t.Fatal("purged Media purged twice")
	}
	page, _ = lib.ListDeleted(ctx, 1, 100)
	for _, m := range page.Items {
		if m.ID == id {
			t.Fatal("purged Media still in trash")
		}
	}
}
