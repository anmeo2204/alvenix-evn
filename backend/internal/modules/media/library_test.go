package media

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
)

const libraryID = "11111111-1111-4111-8111-111111111111"

type libraryRepo struct {
	LibraryRepository
	m       Media
	patch   Patch
	filter  Filter
	err     error
	public  bool
	variant string
}

func (r *libraryRepo) UpdateMedia(_ context.Context, _ string, p Patch) (Media, error) {
	r.patch = p
	r.m.Name = *p.Name
	r.m.FolderID = p.FolderID
	return r.m, r.err
}
func (r *libraryRepo) ListMedia(_ context.Context, f Filter) ([]Media, int, error) {
	r.filter = f
	return []Media{r.m}, 1, r.err
}
func (r *libraryRepo) SetVisibility(_ context.Context, _ string, _ bool) (Media, error) {
	return r.m, r.err
}
func (r *libraryRepo) Delivery(_ context.Context, _ string, v string, p bool) (Media, error) {
	r.public = p
	r.variant = v
	return r.m, r.err
}

type libraryStore struct {
	Storage
	key    string
	closed bool
}
type libraryReader struct {
	io.Reader
	s *libraryStore
}

func (r *libraryReader) Close() error { r.s.closed = true; return nil }
func (s *libraryStore) Open(_ context.Context, key string) (io.ReadCloser, error) {
	s.key = key
	return &libraryReader{strings.NewReader("bytes"), s}, nil
}
func TestLibraryMetadataAndPagination(t *testing.T) {
	r := &libraryRepo{m: Media{ID: libraryID, Backend: "old", Key: "secret", Bytes: 5}}
	s := NewLibrary(r, nil)
	name := "renamed.txt"
	m, e := s.Update(context.Background(), libraryID, Patch{Name: &name, FolderSet: true})
	if e != nil || m.ID != libraryID || m.Backend != "old" || m.Key != "secret" || m.Bytes != 5 {
		t.Fatalf("metadata changed object: %+v %v", m, e)
	}
	b, _ := json.Marshal(m)
	if strings.Contains(string(b), "secret") || strings.Contains(string(b), "backend") {
		t.Fatal(string(b))
	}
	page, e := s.List(context.Background(), Filter{Kind: "document"})
	if e != nil || page.Pagination.PerPage != 20 || r.filter.Kind != "document" || page.Pagination.TotalPages != 1 {
		t.Fatalf("%+v %v", page, e)
	}
	page, e = s.List(context.Background(), Filter{Page: 10000000, PerPage: 100})
	if e != nil || page.Pagination.Page != 10000000 || r.filter.Page != 10000000 {
		t.Fatalf("max page rejected: %+v %v", page, e)
	}
	for _, f := range []Filter{{Page: 10000001}, {Page: -1}, {PerPage: 101}, {Kind: "bad"}, {Status: "deleted"}} {
		if _, e = s.List(context.Background(), f); e == nil {
			t.Fatal("invalid filter accepted")
		}
	}
	for _, p := range []Patch{{}, {Name: new(" ")}, {FolderSet: true, FolderID: new("bad")}} {
		if _, e = s.Update(context.Background(), libraryID, p); e == nil {
			t.Fatal("invalid patch accepted")
		}
	}
}
func TestLibraryDeliveryUsesObjectBackend(t *testing.T) {
	old := &libraryStore{}
	current := &libraryStore{}
	r := &libraryRepo{m: Media{ID: libraryID, Backend: "old", Key: "variant-secret", Bytes: 5, Status: "ready", Visibility: "public"}}
	s := NewLibrary(r, Registry{"old": old, "current": current})
	_, reader, e := s.Open(context.Background(), libraryID, "webp-v1", true)
	if e != nil {
		t.Fatal(e)
	}
	reader.Close()
	if old.key != "variant-secret" || current.key != "" || !old.closed || !r.public || r.variant != "webp-v1" {
		t.Fatal("wrong object resolution")
	}
	r.m.Visibility = "private"
	if _, _, e = s.Open(context.Background(), libraryID, "", true); e == nil {
		t.Fatal("private exposed")
	}
	r.m.Status = "processing"
	if _, _, e = s.Open(context.Background(), libraryID, "", false); e == nil {
		t.Fatal("processing exposed")
	}
	r.err = Conflict()
	if _, e = s.Visibility(context.Background(), libraryID, false); !errors.Is(e, r.err) {
		t.Fatal(e)
	}
}
func TestLibraryFolderValidation(t *testing.T) {
	s := NewLibrary(&libraryRepo{}, nil)
	for _, tc := range []struct {
		id string
		p  FolderPatch
	}{{"", FolderPatch{}}, {"", FolderPatch{Name: new(" ")}}, {libraryID, FolderPatch{}}, {libraryID, FolderPatch{Name: new("name"), ParentSet: true, ParentID: new("bad")}}} {
		if _, e := s.SaveFolder(context.Background(), tc.id, tc.p); e == nil {
			t.Fatal("invalid folder accepted")
		}
	}
	if e := s.DeleteFolder(context.Background(), "bad"); e == nil {
		t.Fatal("invalid folder deletion accepted")
	}
}

func (r *libraryRepo) DeleteMedia(context.Context, string) error { return r.err }
func TestLibraryDelete(t *testing.T) {
	r := &libraryRepo{}
	s := NewLibrary(r, nil)
	if err := s.Delete(context.Background(), "bad"); err == nil {
		t.Fatal("invalid id accepted")
	}
	for _, want := range []error{nil, NotFound(), Conflict(), errors.New("database detail")} {
		r.err = want
		err := s.Delete(context.Background(), libraryID)
		if want == nil && err != nil {
			t.Fatal(err)
		}
		if want != nil && err == nil {
			t.Fatal("missing error")
		}
		if want != nil && strings.Contains(err.Error(), "database detail") {
			t.Fatal("leaked internal error")
		}
	}
}

func (r *libraryRepo) ListDeleted(_ context.Context, page, perPage int) ([]DeletedMedia, int, error) {
	r.filter = Filter{Page: page, PerPage: perPage}
	return nil, 0, r.err
}
func (r *libraryRepo) ListVariants(context.Context, string) ([]VariantInfo, error) {
	return nil, r.err
}
func TestLibraryListDeletedAndVariants(t *testing.T) {
	r := &libraryRepo{}
	s := NewLibrary(r, nil)
	page, e := s.ListDeleted(context.Background(), 0, 0)
	if e != nil || page.Items == nil || page.Pagination.Page != 1 || page.Pagination.PerPage != 20 {
		t.Fatalf("%+v %v", page, e)
	}
	if b, _ := json.Marshal(page); !strings.Contains(string(b), `"items":[]`) {
		t.Fatal(string(b))
	}
	for _, c := range [][2]int{{-1, 20}, {10000001, 20}, {1, 101}, {1, -1}} {
		if _, e = s.ListDeleted(context.Background(), c[0], c[1]); e == nil {
			t.Fatal("invalid page accepted", c)
		}
	}
	v, e := s.Variants(context.Background(), libraryID)
	if e != nil || v == nil || len(v) != 0 {
		t.Fatal(v, e)
	}
	if _, e = s.Variants(context.Background(), "bad"); e == nil {
		t.Fatal("invalid id accepted")
	}
	b, _ := json.Marshal(VariantInfo{Variant: "webp-v1", MIME: "image/webp", Bytes: 3})
	if string(b) != `{"variant":"webp-v1","mime":"image/webp","bytes":3}` {
		t.Fatal(string(b))
	}
}
