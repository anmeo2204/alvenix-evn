package mediahttp

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/media"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/platform/httpapi"
	"golang-core/backend/internal/shared/apperror"
)

const testID = "11111111-1111-4111-8111-111111111111"

type fakeLibrary struct {
	media.LibraryRepository
	m     media.Media
	calls int
	err   error
}
type fakeLifecycleClaim struct{ m media.Media }

func (c fakeLifecycleClaim) Objects() []media.Media { return nil }
func (c fakeLifecycleClaim) Restore(context.Context) (media.Media, error) {
	c.m.Visibility = "private"
	return c.m, nil
}
func (c fakeLifecycleClaim) Purge(context.Context) error { return nil }
func (c fakeLifecycleClaim) Close(context.Context) error { return nil }
func (f *fakeLibrary) ClaimLifecycle(context.Context, string, bool) (media.LifecycleClaim, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return fakeLifecycleClaim{m: f.m}, nil
}

func (f *fakeLibrary) Delivery(_ context.Context, _ string, _ string, _ bool) (media.Media, error) {
	return f.m, nil
}
func (f *fakeLibrary) UpdateMedia(_ context.Context, _ string, _ media.Patch) (media.Media, error) {
	f.calls++
	return f.m, nil
}
func (f *fakeLibrary) SetVisibility(_ context.Context, _ string, _ bool) (media.Media, error) {
	f.calls++
	return f.m, nil
}

type fakeStore struct {
	media.Storage
	closed bool
}
type closeReader struct {
	io.Reader
	s *fakeStore
}

func (r *closeReader) Close() error { r.s.closed = true; return nil }
func (s *fakeStore) Open(context.Context, string) (io.ReadCloser, error) {
	return &closeReader{strings.NewReader("helloEXCESS"), s}, nil
}

type allow struct{ p rbac.Permission }

func (a allow) HasPermission(_ context.Context, _ string, p rbac.Permission) (bool, error) {
	return p == a.p, nil
}

func TestDeliveryAndPatchContract(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := &fakeLibrary{m: media.Media{ID: testID, Name: "file.txt", MIME: "text/plain", Kind: "document", Status: "ready", Visibility: "public", Backend: "historic", Key: "secret", Bytes: 5}}
	store := &fakeStore{}
	h := New(nil, func(c *gin.Context) { c.Next() }, func(c *gin.Context) { c.Next() }, nil).WithLibrary(media.NewLibrary(f, media.Registry{"historic": store}))
	router := gin.New()
	router.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	router.GET("/file/:id", noStore, h.deliver(true))
	router.PATCH("/media/:id", h.patchMedia)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/file/"+testID, nil))
	if w.Code != 200 || w.Body.String() != "hello" || !store.closed || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") || w.Header().Get("Location") != "" {
		t.Fatalf("%d %v %s", w.Code, w.Header(), w.Body.String())
	}
	for _, body := range []string{`{"visibility":"public"}`, `{"name":null}`, `{"folder_id":123}`} {
		w = httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("PATCH", "/media/"+testID, strings.NewReader(body)))
		if w.Code != 400 || !strings.Contains(w.Body.String(), `"error"`) || f.calls != 0 {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
	}
	f.m.Visibility = "private"
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/file/"+testID, nil))
	if w.Code != 404 || strings.Contains(w.Body.String(), "secret") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}

func TestLibraryPermissionBoundary(t *testing.T) {
	for _, tc := range []struct {
		name, method, path string
		session, csrf      bool
		permission         rbac.Permission
		want               int
	}{
		{"delete anonymous", "DELETE", "/media/" + testID, false, false, rbac.MediaDelete, 401},
		{"delete csrf", "DELETE", "/media/" + testID, true, false, rbac.MediaDelete, 403},
		{"delete permission", "DELETE", "/media/" + testID, true, true, rbac.MediaUpdate, 403},
		{"delete allowed", "DELETE", "/media/" + testID, true, true, rbac.MediaDelete, 204},
		{"folders read-only denied", "GET", "/media/folders", true, true, rbac.MediaRead, 403},
		{"folders read allowed", "GET", "/media/folders", true, true, rbac.MediaFoldersRead, 200},
		{"media detail still resolves", "GET", "/media/" + testID, true, true, rbac.MediaRead, 200},
		{"private anonymous", "GET", "/media/" + testID + "/file", false, true, rbac.MediaRead, 401},
		{"private forbidden", "GET", "/media/" + testID + "/variants/webp-v1", true, true, rbac.MediaUpdate, 403},
		{"publish requires publish", "POST", "/media/" + testID + "/publish", true, true, rbac.MediaUpdate, 403},
		{"publish csrf", "POST", "/media/" + testID + "/publish", true, false, rbac.MediaPublish, 403},
		{"publish allowed", "POST", "/media/" + testID + "/publish", true, true, rbac.MediaPublish, 200},
		{"unpublish allowed", "POST", "/media/" + testID + "/unpublish", true, true, rbac.MediaPublish, 200},
		{"restore requires restore", "POST", "/media/" + testID + "/restore", true, true, rbac.MediaUpdate, 403},
		{"restore csrf", "POST", "/media/" + testID + "/restore", true, false, rbac.MediaRestore, 403},
		{"deleted needs restore", "GET", "/media/deleted", true, true, rbac.MediaRead, 403},
		{"deleted anonymous", "GET", "/media/deleted", false, true, rbac.MediaRestore, 401},
		{"deleted allowed", "GET", "/media/deleted", true, true, rbac.MediaRestore, 200},
		{"purge anonymous", "DELETE", "/media/" + testID + "/purge", false, true, rbac.MediaDelete, 401},
		{"purge csrf", "DELETE", "/media/" + testID + "/purge", true, false, rbac.MediaDelete, 403},
		{"purge restore-only denied", "DELETE", "/media/" + testID + "/purge", true, true, rbac.MediaRestore, 403},
		{"purge allowed", "DELETE", "/media/" + testID + "/purge", true, true, rbac.MediaDelete, 204},
		{"variants needs read", "GET", "/media/" + testID + "/variants", true, true, rbac.MediaUpdate, 403},
		{"variants anonymous", "GET", "/media/" + testID + "/variants", false, true, rbac.MediaRead, 401},
		{"variants allowed", "GET", "/media/" + testID + "/variants", true, true, rbac.MediaRead, 200},
		{"restore allowed", "POST", "/media/" + testID + "/restore", true, true, rbac.MediaRestore, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeLibrary{}
			auth := func(c *gin.Context) {
				if !tc.session {
					httpapi.Fail(c, apperror.New(apperror.Unauthorized, "", nil))
					return
				}
				if tc.session {
					c.Request = c.Request.WithContext(identity.WithPrincipal(c.Request.Context(), identity.Principal{User: identity.User{ID: testID}}))
				}
				c.Next()
			}
			csrf := func(c *gin.Context) {
				if !tc.csrf {
					httpapi.Fail(c, apperror.New(apperror.Forbidden, "", nil))
					return
				}
				c.Next()
			}
			h := New(nil, auth, csrf, allow{tc.permission}).WithLibrary(media.NewLibrary(f, nil))
			router := gin.New()
			router.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
			h.Register(router.Group(""))
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			if w.Code != tc.want || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
			if tc.want != 200 && tc.want != 204 && f.calls != 0 {
				t.Fatal("unauthorized mutation")
			}
		})
	}
}
func (f *fakeLibrary) ListMedia(_ context.Context, p media.Filter) ([]media.Media, int, error) {
	f.calls++
	return []media.Media{f.m}, 3, nil
}
func (f *fakeLibrary) GetMedia(context.Context, string) (media.Media, error) { return f.m, nil }
func TestLibraryMetadataEnvelopes(t *testing.T) {
	f := &fakeLibrary{m: media.Media{ID: testID, Backend: "secret-backend", Key: "secret-key", Name: "hello.txt"}}
	h := New(nil, nil, nil, nil).WithLibrary(media.NewLibrary(f, nil))
	router := gin.New()
	router.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	router.GET("/media", h.listMedia)
	router.GET("/media/:id", h.getMedia)
	for _, path := range []string{"/media?page=2&per_page=2&kind=document&status=ready&folder_id=" + testID, "/media/" + testID} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		body := w.Body.String()
		if w.Code != 200 || !strings.Contains(body, `"data"`) || !strings.Contains(body, `"folder_id":null`) || strings.Contains(body, "secret") {
			t.Fatalf("%d %s", w.Code, body)
		}
		if strings.Contains(path, "?") && (!strings.Contains(body, `"items"`) || !strings.Contains(body, `"total_pages":2`) || !strings.Contains(body, `"page":2`)) {
			t.Fatal(body)
		}
	}
	for _, path := range []string{"/media?page=10000001", "/media?page=0", "/media?per_page=101", "/media?kind=invalid", "/media?folder_id=bad", "/media/bad"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 400 || !strings.Contains(w.Body.String(), `"error"`) {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
	}
}

func (f *fakeLibrary) ListFolders(context.Context) ([]media.Folder, error) {
	f.calls++
	return []media.Folder{}, nil
}
func TestLibraryMaxPageHTTP(t *testing.T) {
	f := &fakeLibrary{}
	h := New(nil, nil, nil, nil).WithLibrary(media.NewLibrary(f, nil))
	router := gin.New()
	router.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	router.GET("/media", h.listMedia)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/media?page=10000000&per_page=100", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"page":10000000`) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}

func (f *fakeLibrary) DeleteMedia(context.Context, string) error { f.calls++; return f.err }
func TestDeleteMediaResponses(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want int
	}{{nil, 204}, {media.NotFound(), 404}, {media.Conflict(), 409}} {
		f := &fakeLibrary{err: tc.err}
		h := New(nil, nil, nil, nil).WithLibrary(media.NewLibrary(f, nil))
		router := gin.New()
		router.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
		router.DELETE("/media/:id", noStore, h.deleteMedia)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("DELETE", "/media/"+testID, nil))
		if w.Code != tc.want || w.Header().Get("Cache-Control") != "no-store" || f.calls != 1 {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		if tc.want == 204 && w.Body.Len() != 0 {
			t.Fatal("204 body")
		}
		if tc.want != 204 && !strings.Contains(w.Body.String(), `"error"`) {
			t.Fatal(w.Body.String())
		}
	}
}
func TestRestoreMediaResponses(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want int
	}{{nil, 200}, {media.NotFound(), 404}, {media.Conflict(), 409}} {
		f := &fakeLibrary{m: media.Media{ID: testID, Visibility: "public"}, err: tc.err}
		h := New(nil, nil, nil, nil).WithLibrary(media.NewLibrary(f, nil))
		router := gin.New()
		router.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
		router.POST("/media/:id/restore", noStore, h.restoreMedia)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("POST", "/media/"+testID+"/restore", nil))
		if w.Code != tc.want || w.Header().Get("Cache-Control") != "no-store" || f.calls != 1 {
			t.Fatal(w.Code, w.Body.String())
		}
		if tc.want == 200 && (!strings.Contains(w.Body.String(), `"visibility":"private"`) || !strings.Contains(w.Body.String(), `"data"`)) {
			t.Fatal(w.Body.String())
		}
		if tc.want != 200 && !strings.Contains(w.Body.String(), `"error"`) {
			t.Fatal(w.Body.String())
		}
	}
}

func (f *fakeLibrary) ListDeleted(context.Context, int, int) ([]media.DeletedMedia, int, error) {
	f.calls++
	return []media.DeletedMedia{{Media: media.Media{ID: testID, Backend: "secret-backend", Key: "secret-key"}}}, 1, nil
}
func (f *fakeLibrary) ListVariants(context.Context, string) ([]media.VariantInfo, error) {
	f.calls++
	return []media.VariantInfo{{Variant: "webp-v1", MIME: "image/webp", Bytes: 3}}, f.err
}
func (f *fakeLibrary) ClaimPurgeNow(context.Context, string) (media.LifecycleClaim, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return fakeLifecycleClaim{m: f.m}, nil
}
func TestPurgeAndDeletedAndVariantsResponses(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want int
	}{{nil, 204}, {media.NotFound(), 404}, {media.Conflict(), 409}} {
		f := &fakeLibrary{err: tc.err}
		h := New(nil, nil, nil, nil).WithLibrary(media.NewLibrary(f, nil))
		router := gin.New()
		router.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
		router.DELETE("/media/:id/purge", noStore, h.purgeMedia)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("DELETE", "/media/"+testID+"/purge", nil))
		if w.Code != tc.want || w.Header().Get("Cache-Control") != "no-store" || f.calls != 1 {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
	}
	f := &fakeLibrary{}
	h := New(nil, nil, nil, nil).WithLibrary(media.NewLibrary(f, nil))
	router := gin.New()
	router.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	router.GET("/media/deleted", h.listDeleted)
	router.GET("/media/:id/variants", h.listVariants)
	router.DELETE("/media/:id/purge", h.purgeMedia)
	for path, want := range map[string]string{"/media/deleted?page=2": `"deleted_at"`, "/media/" + testID + "/variants": `"variant":"webp-v1"`} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), want) || strings.Contains(w.Body.String(), "secret") {
			t.Fatalf("%s %d %s", path, w.Code, w.Body.String())
		}
	}
	for _, path := range []string{"/media/deleted?page=0", "/media/deleted?per_page=101", "/media/bad/variants"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 400 {
			t.Fatalf("%s %d", path, w.Code)
		}
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("DELETE", "/media/bad/purge", nil))
	if w.Code != 400 {
		t.Fatal(w.Code)
	}
}
