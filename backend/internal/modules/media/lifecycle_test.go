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
	err   error
	now   int
}

func (r *lifecycleRepo) ClaimPurgeNow(context.Context, string) (LifecycleClaim, error) {
	r.now++
	if r.err != nil {
		return nil, r.err
	}
	return r.claim, nil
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

func TestPurgeNowDeletesObjectsThenPurges(t *testing.T) {
	claim := &testLifecycleClaim{objects: []Media{{Backend: "old", Key: "original"}, {Backend: "old", Key: "variant"}}}
	store := &lifecycleStore{objects: map[string]string{"original": "hello", "variant": "image"}, deleteErr: errors.New("storage failure")}
	repo := &lifecycleRepo{claim: claim}
	lib := NewLibrary(repo, Registry{"old": store})
	if e := lib.PurgeNow(context.Background(), "bad"); e == nil || repo.now != 0 {
		t.Fatal("invalid id accepted", e)
	}
	if e := lib.PurgeNow(context.Background(), libraryID); e == nil || claim.purged {
		t.Fatal("purged despite storage failure", e)
	}
	store.deleteErr = nil
	if e := lib.PurgeNow(context.Background(), libraryID); e != nil || !claim.purged || len(store.deleted) != 2 {
		t.Fatal(e, store.deleted)
	}
}

func TestPurgeNowPropagatesClaimErrors(t *testing.T) {
	for _, want := range []error{NotFound(), Conflict()} {
		claim := &testLifecycleClaim{}
		lib := NewLibrary(&lifecycleRepo{claim: claim, err: want}, nil)
		if e := lib.PurgeNow(context.Background(), libraryID); !errors.Is(e, want) || claim.purged {
			t.Fatal(e)
		}
	}
}

func TestPurgeNowDoesNotChangeWorkerClaim(t *testing.T) {
	// The worker path must keep using ClaimLifecycle (retention enforced there).
	claim := &testLifecycleClaim{objects: []Media{{Backend: "old", Key: "original"}}}
	store := &lifecycleStore{objects: map[string]string{"original": "x"}}
	repo := &lifecycleRepo{claim: claim, ids: []string{libraryID}}
	if n, e := NewLibrary(repo, Registry{"old": store}).Purge(context.Background(), 1); n != 1 || e != nil || repo.now != 0 {
		t.Fatal(n, e, repo.now)
	}
}
