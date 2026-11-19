package media_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"golang-core/backend/internal/modules/media"
	"golang-core/backend/internal/modules/media/local"
	"golang-core/backend/internal/modules/media/s3store"
)

var fault = errors.New("injected failure")

type memoryRepo struct {
	mu                                        sync.Mutex
	intents                                   map[string]media.Intent
	rows                                      map[string]media.Media
	locked                                    map[string]bool
	createErr, completeErr, readErr, retryErr error
	commitDespiteError                        bool
}

func newRepo() *memoryRepo {
	return &memoryRepo{intents: map[string]media.Intent{}, rows: map[string]media.Media{}, locked: map[string]bool{}}
}
func (r *memoryRepo) Create(_ context.Context, i media.Intent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.createErr != nil {
		return r.createErr
	}
	r.intents[i.ID] = i
	return nil
}
func (r *memoryRepo) Claim(_ context.Context, id string) (media.Claim, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.locked[id] {
		return nil, media.ErrUnavailable
	}
	i, ok := r.intents[id]
	if !ok {
		return nil, media.ErrUnavailable
	}
	r.locked[id] = true
	return &memoryClaim{r: r, i: i}, nil
}
func (r *memoryRepo) Expired(_ context.Context, now time.Time, limit int) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var ids []string
	for id, i := range r.intents {
		if len(ids) == limit {
			break
		}
		if i.State != "complete" && !i.Deadline.After(now) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}
func (r *memoryRepo) expire() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, i := range r.intents {
		i.Deadline = time.Now().Add(-time.Hour)
		r.intents[id] = i
	}
}

type memoryClaim struct {
	r *memoryRepo
	i media.Intent
}

func (c *memoryClaim) Intent() media.Intent { return c.i }
func (c *memoryClaim) Ready(context.Context) (bool, error) {
	c.r.mu.Lock()
	defer c.r.mu.Unlock()
	_, ok := c.r.rows[c.i.ID]
	return ok, c.r.readErr
}
func (c *memoryClaim) Complete(_ context.Context, m media.Media) error {
	c.r.mu.Lock()
	defer c.r.mu.Unlock()
	if c.r.completeErr == nil || c.r.commitDespiteError {
		c.r.rows[m.ID] = m
		i := c.r.intents[m.ID]
		i.State = "complete"
		c.r.intents[m.ID] = i
	}
	return c.r.completeErr
}
func (c *memoryClaim) Retry(_ context.Context, next time.Time) error {
	c.r.mu.Lock()
	defer c.r.mu.Unlock()
	if c.r.retryErr != nil {
		return c.r.retryErr
	}
	i := c.r.intents[c.i.ID]
	i.State = "cleanup"
	if _, ok := c.r.rows[i.ID]; ok {
		i.State = "complete"
	}
	i.Deadline = next
	c.r.intents[i.ID] = i
	return nil
}
func (c *memoryClaim) Close(context.Context) error {
	c.r.mu.Lock()
	defer c.r.mu.Unlock()
	delete(c.r.locked, c.i.ID)
	return nil
}

type faultStore struct {
	media.Storage
	putErr, deleteErr error
	afterWrite        func()
}

func (s *faultStore) PutCreate(ctx context.Context, k string, r io.Reader, n int64) error {
	if e := s.Storage.PutCreate(ctx, k, r, n); e != nil {
		return e
	}
	if s.afterWrite != nil {
		s.afterWrite()
	}
	return s.putErr
}
func (s *faultStore) Delete(ctx context.Context, k string) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	return s.Storage.Delete(ctx, k)
}
func setup(t *testing.T, r *memoryRepo, stores media.Registry, backend string) *media.Service {
	t.Helper()
	s, e := media.NewService(r, stores, backend, t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}
func localStore(t *testing.T) *local.Store {
	t.Helper()
	s, e := local.New(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}
func upload(s *media.Service) (media.Media, error) {
	return s.Upload(context.Background(), "hello.txt", "text/plain", strings.NewReader("hello world"), nil)
}
func TestUploadVerifiedDistinct(t *testing.T) {
	r := newRepo()
	store := localStore(t)
	s := setup(t, r, media.Registry{"local": store}, "local")
	a, e := upload(s)
	if e != nil {
		t.Fatal(e)
	}
	b, e := upload(s)
	if e != nil {
		t.Fatal(e)
	}
	sum := sha256.Sum256([]byte("hello world"))
	if a.ID == b.ID || a.Key == b.Key || a.ID == a.Key || a.Checksum != hex.EncodeToString(sum[:]) || a.Bytes != 11 || a.MIME != "text/plain" || a.Status != "ready" || a.Visibility != "private" {
		t.Fatalf("invalid verified metadata: %+v", a)
	}
	if len(r.rows) != 2 {
		t.Fatal("missing ready rows")
	}
	data, e := jsonMedia(a)
	if e != nil || strings.Contains(data, a.Key) || strings.Contains(data, "backend") {
		t.Fatal("private storage metadata leaked")
	}
}
func TestFailureRecovery(t *testing.T) {
	for _, kind := range []string{"intent", "post-write", "final-commit", "ambiguous-commit", "delete-retry", "read-failure", "retry-commit"} {
		t.Run(kind, func(t *testing.T) {
			r := newRepo()
			store := &faultStore{Storage: localStore(t)}
			s := setup(t, r, media.Registry{"local": store}, "local")
			switch kind {
			case "intent":
				r.createErr = fault
			case "post-write":
				store.putErr = fault
			default:
				r.completeErr = fault
			}
			if kind == "ambiguous-commit" {
				r.commitDespiteError = true
			}
			if _, e := upload(s); e == nil {
				t.Fatal("failure returned success")
			}
			if kind == "intent" {
				if len(r.intents) != 0 {
					t.Fatal("unexpected intent")
				}
				return
			}
			var in media.Intent
			for _, i := range r.intents {
				in = i
			}
			exists, e := store.Exists(context.Background(), in.Key)
			if e != nil || !exists {
				t.Fatal("expected durable post-write object")
			}
			r.expire()
			if kind == "delete-retry" {
				store.deleteErr = fault
			}
			if kind == "read-failure" {
				r.readErr = fault
			}
			if kind == "retry-commit" {
				r.retryErr = fault
			}
			_, e = s.Recover(context.Background(), 100)
			if kind == "delete-retry" || kind == "read-failure" || kind == "retry-commit" {
				if e == nil {
					t.Fatal("expected recovery failure")
				}
				store.deleteErr = nil
				r.readErr = nil
				r.retryErr = nil
				r.expire()
				if _, e = s.Recover(context.Background(), 100); e != nil {
					t.Fatal(e)
				}
			} else if e != nil {
				t.Fatal(e)
			}
			exists, e = store.Exists(context.Background(), in.Key)
			if e != nil {
				t.Fatal(e)
			}
			if exists != (kind == "ambiguous-commit") {
				t.Fatalf("unsafe cleanup: exists=%v", exists)
			}
			if kind != "ambiguous-commit" && r.intents[in.ID].State != "cleanup" {
				t.Fatal("missing retained tombstone")
			}
		})
	}
}
func TestRecoveryPreservesReadyWithPendingIntent(t *testing.T) {
	r := newRepo()
	store := localStore(t)
	s := setup(t, r, media.Registry{"local": store}, "local")
	m, e := upload(s)
	if e != nil {
		t.Fatal(e)
	}
	i := r.intents[m.ID]
	i.State = "pending"
	r.intents[m.ID] = i
	r.expire()
	if _, e = s.Recover(context.Background(), 1); e != nil {
		t.Fatal(e)
	}
	ok, _ := store.Exists(context.Background(), m.Key)
	if !ok || r.intents[m.ID].State != "complete" {
		t.Fatal("committed Media not preserved")
	}
}
func TestUploadRecoveryInterleavingAndLateWrite(t *testing.T) {
	r := newRepo()
	base := localStore(t)
	entered, release := make(chan struct{}), make(chan struct{})
	store := &faultStore{Storage: base, afterWrite: func() { close(entered); <-release }}
	s := setup(t, r, media.Registry{"local": store}, "local")
	done := make(chan error, 1)
	go func() { _, e := upload(s); done <- e }()
	<-entered
	r.expire()
	n, e := s.Recover(context.Background(), 100)
	if e != nil || n != 0 {
		t.Fatal("recovery touched active writer")
	}
	close(release)
	if e = <-done; e != nil {
		t.Fatal(e)
	}
	// A retained tombstone handles even a remote object that appears after cleanup.
	r2 := newRepo()
	s2 := setup(t, r2, media.Registry{"local": base}, "local")
	id := "00000000-0000-4000-8000-000000000001"
	i := media.Intent{ID: id, Backend: "local", Key: id, Name: "x.txt", State: "pending", Deadline: time.Now().Add(-time.Hour)}
	_ = r2.Create(context.Background(), i)
	if _, e = s2.Recover(context.Background(), 1); e != nil {
		t.Fatal(e)
	}
	if e = base.PutCreate(context.Background(), id, strings.NewReader("late"), 4); e != nil {
		t.Fatal(e)
	}
	r2.expire()
	if _, e = s2.Recover(context.Background(), 1); e != nil {
		t.Fatal(e)
	}
	exists, _ := base.Exists(context.Background(), id)
	if exists {
		t.Fatal("late remote write not retried")
	}
}
func TestRecoveryBatchBound(t *testing.T) {
	r := newRepo()
	s := setup(t, r, media.Registry{"local": localStore(t)}, "local")
	for range 3 {
		_, _ = s.Upload(context.Background(), "empty.txt", "text/plain", strings.NewReader(""), nil)
	}
	r.expire()
	n, e := s.Recover(context.Background(), 2)
	if e != nil || n != 2 {
		t.Fatalf("batch: %d %v", n, e)
	}
	if _, e = s.Recover(context.Background(), 1001); e == nil {
		t.Fatal("unbounded recovery allowed")
	}
}

func TestBackendSwitchProductionAdapters(t *testing.T) {
	var mu sync.Mutex
	objects := map[string][]byte{}
	puts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		k := r.URL.Path
		if r.Header.Get("Authorization") == "" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.Header.Get("x-amz-acl") != "" {
			t.Error("unexpected ACL")
		}
		switch r.Method {
		case "PUT":
			puts++
			if r.Header.Get("If-None-Match") != "*" {
				t.Error("missing conditional create")
			}
			if _, ok := objects[k]; ok {
				w.WriteHeader(412)
				return
			}
			b, e := io.ReadAll(r.Body)
			if e != nil {
				t.Error(e)
			}
			objects[k] = b
		case "GET":
			b, ok := objects[k]
			if !ok {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(b)
		case "HEAD":
			if _, ok := objects[k]; !ok {
				w.WriteHeader(404)
			}
		case "DELETE":
			delete(objects, k)
			w.WriteHeader(204)
		default:
			t.Error("unexpected method")
		}
	}))
	defer server.Close()
	local := localStore(t)
	s3 := s3store.New(server.URL, "test-region", "private-bucket", "fixture-access", "fixture-secret")
	stores := media.Registry{"local": local, "s3": s3}
	repo := newRepo()
	a, e := upload(setup(t, repo, stores, "local"))
	if e != nil {
		t.Fatal(e)
	}
	b, e := upload(setup(t, repo, stores, "s3"))
	if e != nil {
		t.Fatal(e)
	}
	if a.Backend != "local" || b.Backend != "s3" || puts != 1 {
		t.Fatal("default altered persisted routing")
	}
	for _, m := range []media.Media{repo.rows[a.ID], repo.rows[b.ID]} {
		exists, e := stores.Exists(context.Background(), m)
		if e != nil || !exists {
			t.Fatalf("exists: %v", e)
		}
		r, e := stores.Open(context.Background(), m)
		if e != nil {
			t.Fatal(e)
		}
		data, e := io.ReadAll(r)
		_ = r.Close()
		if e != nil || !bytes.Equal(data, []byte("hello world")) {
			t.Fatal("wrong original")
		}
	}
	public, e := http.Get(server.URL + "/private-bucket/" + b.Key)
	if e != nil {
		t.Fatal(e)
	}
	_ = public.Body.Close()
	if public.StatusCode != 403 {
		t.Fatal("anonymous object access allowed")
	}
	if e = s3.PutCreate(context.Background(), b.Key, strings.NewReader("changed"), 7); e == nil {
		t.Fatal("S3 overwrote original")
	}
	if e = stores.Delete(context.Background(), b); e != nil {
		t.Fatal(e)
	}
	exists, e := stores.Exists(context.Background(), b)
	if e != nil || exists {
		t.Fatalf("S3 delete/exists: %v %v", exists, e)
	}
}

// Keep serialization assertions at the public struct boundary too.

func jsonMedia(m media.Media) (string, error) { b, e := json.Marshal(m); return string(b), e }

type countedReader struct{ n int64 }

func (r *countedReader) Read(b []byte) (int, error) {
	for i := range b {
		b[i] = 'a'
	}
	r.n += int64(len(b))
	return len(b), nil
}
func TestFileReadsAtMostLimitPlusOne(t *testing.T) {
	r := newRepo()
	store := localStore(t)
	s := setup(t, r, media.Registry{"local": store}, "local")
	input := &countedReader{}
	if _, e := s.Upload(context.Background(), "x.txt", "text/plain", input, nil); e == nil {
		t.Fatal("oversized file allowed")
	}
	if input.n != media.MaxFileBytes+1 || len(r.rows) != 0 {
		t.Fatalf("read %d bytes", input.n)
	}
}

func TestImageUploadProcessingOriginalImmutable(t *testing.T) {
	r := newRepo()
	store := localStore(t)
	s := setup(t, r, media.Registry{"local": store}, "local")
	var b bytes.Buffer
	if e := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 3, 2))); e != nil {
		t.Fatal(e)
	}
	original := bytes.Clone(b.Bytes())
	m, e := s.Upload(context.Background(), "image.png", "image/png", &b, nil)
	if e != nil {
		t.Fatal(e)
	}
	if m.Status != "processing" || r.rows[m.ID].Status != "processing" {
		t.Fatal("image response must be processing")
	}
	f, e := store.Open(context.Background(), m.Key)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	got, e := io.ReadAll(f)
	if e != nil || !bytes.Equal(got, original) {
		t.Fatal("original changed")
	}
	sum := sha256.Sum256(original)
	if m.Checksum != hex.EncodeToString(sum[:]) {
		t.Fatal("original checksum changed")
	}
}
