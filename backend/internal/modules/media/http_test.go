package media_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http/httptest"
	"net/textproto"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"golang-core/backend/internal/modules/identity"
	"golang-core/backend/internal/modules/media"
	"golang-core/backend/internal/modules/media/local"
	"golang-core/backend/internal/modules/media/mediahttp"
	"golang-core/backend/internal/modules/rbac"
	"golang-core/backend/internal/platform/httpapi"
)

type permit struct{}

func (permit) HasPermission(context.Context, string, rbac.Permission) (bool, error) { return true, nil }
func multipartFile(t *testing.T, name, mime string, data []byte, extra bool) ([]byte, string) {
	t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="file"; filename="`+name+`"`)
	h.Set("Content-Type", mime)
	p, e := w.CreatePart(h)
	if e != nil {
		t.Fatal(e)
	}
	_, _ = p.Write(data)
	if extra {
		_ = w.WriteField("extra", "not allowed")
	}
	_ = w.Close()
	return b.Bytes(), w.FormDataContentType()
}
func mediaRouter(s *media.Service) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(httpapi.Middleware(slog.New(slog.NewTextHandler(io.Discard, nil))))
	auth := func(c *gin.Context) {
		c.Request = c.Request.WithContext(identity.WithPrincipal(c.Request.Context(), identity.Principal{User: identity.User{ID: "user"}}))
		c.Next()
	}
	mediahttp.New(s, auth, func(c *gin.Context) { c.Next() }, permit{}).Register(r.Group("/api/v1"))
	return r
}
func TestHTTPUploadEnvelope(t *testing.T) {
	r := newRepo()
	s := setup(t, r, media.Registry{"local": localStore(t)}, "local")
	router := mediaRouter(s)
	body, ct := multipartFile(t, "hello.txt", "text/plain", []byte("hello"), false)
	req := httptest.NewRequest("POST", "/api/v1/media", bytes.NewReader(body))
	req.Header.Set("Content-Type", ct)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != 201 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	var envelope map[string]json.RawMessage
	if e := json.Unmarshal(w.Body.Bytes(), &envelope); e != nil || len(envelope) != 1 {
		t.Fatal("bad envelope")
	}
	var fields map[string]any
	_ = json.Unmarshal(envelope["data"], &fields)
	want := []string{"folder_id", "id", "name", "verified_mime", "bytes", "checksum", "kind", "visibility", "status", "created_at"}
	if len(fields) != len(want) {
		t.Fatalf("unexpected fields: %v", fields)
	}
	for _, k := range want {
		if _, ok := fields[k]; !ok {
			t.Fatalf("missing %s", k)
		}
	}
	if fields["verified_mime"] != "text/plain" || fields["visibility"] != "private" || fields["bytes"] != float64(5) {
		t.Fatal("incorrect metadata")
	}
}
func TestHTTPInvalidInputsNeverPublish(t *testing.T) {
	for _, tc := range []struct {
		name, file, mime                    string
		data                                []byte
		extra, truncate, raw, unknownLength bool
		length                              int64
	}{
		{name: "empty", file: "x.txt", mime: "text/plain"}, {name: "mismatch", file: "x.png", mime: "image/png", data: []byte("hello")}, {name: "declared mismatch", file: "x.txt", mime: "image/png", data: []byte("hello")}, {name: "unsupported", file: "x.exe", mime: "application/octet-stream", data: []byte("hello")}, {name: "extra part", file: "x.txt", mime: "text/plain", data: []byte("hello"), extra: true}, {name: "truncated", file: "x.txt", mime: "text/plain", data: []byte("hello"), truncate: true}, {name: "malformed", raw: true}, {name: "file limit", file: "x.txt", mime: "text/plain", data: bytes.Repeat([]byte("a"), int(media.MaxFileBytes+1))}, {name: "request length", file: "x.txt", mime: "text/plain", data: []byte("hello"), length: media.MaxRequestBytes + 1}, {name: "streamed request limit", file: "x.txt", mime: "text/plain", data: []byte("hello"), unknownLength: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := newRepo()
			storeDir := t.TempDir()
			store, e := local.New(storeDir)
			if e != nil {
				t.Fatal(e)
			}
			defer store.Close()
			s := setup(t, repo, media.Registry{"local": store}, "local")
			router := mediaRouter(s)
			body, ct := multipartFile(t, tc.file, tc.mime, tc.data, tc.extra)
			if tc.truncate {
				body = body[:len(body)-12]
			}
			if tc.raw {
				body = []byte("invalid")
				ct = "multipart/form-data; boundary=nope"
			}
			if tc.unknownLength {
				body = append(body, bytes.Repeat([]byte("z"), int(media.MaxRequestBytes))...)
			}
			req := httptest.NewRequest("POST", "/api/v1/media", bytes.NewReader(body))
			req.Header.Set("Content-Type", ct)
			if tc.length > 0 {
				req.ContentLength = tc.length
			}
			if tc.unknownLength {
				req.ContentLength = -1
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != 400 || !strings.Contains(w.Body.String(), `"code":"VALIDATION_ERROR"`) {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
			if len(repo.rows) != 0 {
				t.Fatal("invalid input ready")
			}
			files, e := os.ReadDir(storeDir)
			if e != nil || len(files) != 0 {
				t.Fatal("invalid input published object")
			}
		})
	}
}
func TestHTTPStorageOrCommitFailureNever201(t *testing.T) {
	for _, db := range []bool{false, true} {
		repo := newRepo()
		store := &faultStore{Storage: localStore(t), putErr: fault}
		if db {
			store.putErr = nil
			repo.completeErr = fault
		}
		s := setup(t, repo, media.Registry{"local": store}, "local")
		body, ct := multipartFile(t, "x.txt", "text/plain", []byte("hello"), false)
		req := httptest.NewRequest("POST", "/api/v1/media", bytes.NewReader(body))
		req.Header.Set("Content-Type", ct)
		w := httptest.NewRecorder()
		mediaRouter(s).ServeHTTP(w, req)
		if w.Code != 500 || len(repo.intents) != 1 {
			t.Fatalf("false success or lost intent: %d", w.Code)
		}
	}
}

func TestHTTPImageUploadProcessing(t *testing.T) {
	var b bytes.Buffer
	if e := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 2, 2))); e != nil {
		t.Fatal(e)
	}
	repo := newRepo()
	service := setup(t, repo, media.Registry{"local": localStore(t)}, "local")
	body, ct := multipartFile(t, "image.png", "image/png", b.Bytes(), false)
	req := httptest.NewRequest("POST", "/api/v1/media", bytes.NewReader(body))
	req.Header.Set("Content-Type", ct)
	response := httptest.NewRecorder()
	mediaRouter(service).ServeHTTP(response, req)
	var envelope struct {
		Data media.Media `json:"data"`
	}
	if e := json.Unmarshal(response.Body.Bytes(), &envelope); e != nil || response.Code != 201 || envelope.Data.Status != "processing" {
		t.Fatal("image upload response", response.Code, response.Body.String())
	}
}
