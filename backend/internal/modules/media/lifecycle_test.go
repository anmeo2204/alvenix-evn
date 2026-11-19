package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"
)

type lifecycleRepo struct {
	LibraryRepository
	claim *testLifecycleClaim
	ids   []string
}

func (r *lifecycleRepo) ClaimLifecycle(context.Context, string, bool) (LifecycleClaim, error) {
	return r.claim, nil
}
func (r *lifecycleRepo) DueMedia(context.Context, int) ([]string, error) { return r.ids, nil }

type testLifecycleClaim struct {
	objects          []Media
	restored, purged bool
}

func (c *testLifecycleClaim) Objects() []Media { return c.objects }
func (c *testLifecycleClaim) Restore(context.Context) (Media, error) {
	c.restored = true
	m := c.objects[0]
	m.Visibility = "private"
	return m, nil
}
func (c *testLifecycleClaim) Purge(context.Context) error { c.purged = true; return nil }
func (c *testLifecycleClaim) Close(context.Context) error { return nil }

type lifecycleStore struct {
	Storage
	objects   map[string]string
	deleteErr error
	deleted   []string
}

func (s *lifecycleStore) Open(_ context.Context, key string) (io.ReadCloser, error) {
	b, ok := s.objects[key]
	if !ok {
		return nil, errors.New("missing")
	}
	return io.NopCloser(strings.NewReader(b)), nil
}
func (s *lifecycleStore) Delete(_ context.Context, key string) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	s.deleted = append(s.deleted, key)
	delete(s.objects, key)
	return nil
}
func (s *lifecycleStore) Exists(_ context.Context, key string) (bool, error) {
	_, ok := s.objects[key]
	return ok, nil
}

func TestLifecycleRestoreChecksAllPersistedBytes(t *testing.T) {
	sum := func(b string) string { h := sha256.Sum256([]byte(b)); return hex.EncodeToString(h[:]) }
	claim := &testLifecycleClaim{objects: []Media{{Backend: "old", Key: "original", Bytes: 5, Checksum: sum("hello")}, {Backend: "old", Key: "variant", Bytes: 5, Checksum: sum("image")}}}
	store := &lifecycleStore{objects: map[string]string{"original": "hello", "variant": "image"}}
	lib := NewLibrary(&lifecycleRepo{claim: claim}, Registry{"old": store})
	for _, bad := range []string{"changed", ""} {
		store.objects["variant"] = bad
		if _, e := lib.Restore(context.Background(), libraryID); e == nil || claim.restored {
			t.Fatal("restored with bad variant bytes", e)
		}
	}
	store.objects["variant"] = "image"
	m, e := lib.Restore(context.Background(), libraryID)
	if e != nil || !claim.restored || m.Visibility != "private" {
		t.Fatal(m, e)
	}
}

func TestLifecyclePurgeRetriesStorageFailure(t *testing.T) {
	claim := &testLifecycleClaim{objects: []Media{{Backend: "old", Key: "original"}, {Backend: "old", Key: "variant"}}}
	store := &lifecycleStore{objects: map[string]string{"original": "hello", "variant": "image"}, deleteErr: errors.New("storage failure")}
	lib := NewLibrary(&lifecycleRepo{claim: claim, ids: []string{libraryID}}, Registry{"old": store})
	if n, e := lib.Purge(context.Background(), 1); n != 0 || e == nil || claim.purged {
		t.Fatal(n, e)
	}
	store.deleteErr = nil
	if n, e := lib.Purge(context.Background(), 1); n != 1 || e != nil || !claim.purged || len(store.deleted) != 2 {
		t.Fatal(n, e, store.deleted)
	}
}

type auditRepo struct{ objects []AuditObject }

func (r auditRepo) AuditObjects(context.Context, int, int) ([]AuditObject, error) {
	return r.objects, nil
}

type orphanRepo struct{ objects []VariantObject }

func (r orphanRepo) AbandonedImages(context.Context, int) ([]VariantObject, error) {
	return r.objects, nil
}
func TestReconciliationDetectsDivergenceAndRetriesOrphans(t *testing.T) {
	store := &lifecycleStore{objects: map[string]string{"live": "bytes", "orphan": "bytes", "orphan.part": "partial"}}
	registry := Registry{"old": store}
	if n, e := Audit(context.Background(), auditRepo{[]AuditObject{{Media: Media{Backend: "old", Key: "live"}, Present: true}, {Media: Media{Backend: "old", Key: "missing"}, Present: true}}}, registry, 10, 0); n != 2 || e == nil {
		t.Fatal(n, e)
	}
	store.deleteErr = errors.New("delete failed")
	if n, e := ReconcileVariants(context.Background(), orphanRepo{[]VariantObject{{Backend: "old", Key: "orphan"}}}, registry, 10); n != 0 || e == nil {
		t.Fatal(n, e)
	}
	store.deleteErr = nil
	if n, e := ReconcileVariants(context.Background(), orphanRepo{[]VariantObject{{Backend: "old", Key: "orphan"}}}, registry, 10); n != 1 || e != nil {
		t.Fatal(n, e)
	}
}
