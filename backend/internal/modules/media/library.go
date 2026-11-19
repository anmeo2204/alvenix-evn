package media

import (
	"context"
	"errors"
	"io"
	"regexp"
	"strings"
	"time"

	"golang-core/backend/internal/shared/apperror"
)

var idPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func ValidID(id string) bool { return idPattern.MatchString(id) }
func NotFound() error        { return apperror.New(apperror.NotFound, "Media not found", nil) }
func Conflict() error {
	return apperror.New(apperror.Conflict, "Media operation conflicts with existing references", nil)
}

type Folder struct {
	ID        string    `json:"id"`
	ParentID  *string   `json:"parent_id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
type Patch struct {
	Name      *string
	FolderSet bool
	FolderID  *string
}
type FolderPatch struct {
	Name      *string
	ParentSet bool
	ParentID  *string
}
type Filter struct {
	Page, PerPage int
	FolderID      *string
	Kind, Status  string
}
type Pagination struct {
	Page       int `json:"page"`
	PerPage    int `json:"per_page"`
	Total      int `json:"total"`
	TotalPages int `json:"total_pages"`
}
type LibraryPage struct {
	Items      []Media    `json:"items"`
	Pagination Pagination `json:"pagination"`
}
type LibraryRepository interface {
	ListMedia(context.Context, Filter) ([]Media, int, error)
	GetMedia(context.Context, string) (Media, error)
	UpdateMedia(context.Context, string, Patch) (Media, error)
	SetVisibility(context.Context, string, bool) (Media, error)
	DeleteMedia(context.Context, string) error
	ListFolders(context.Context) ([]Folder, error)
	CreateFolder(context.Context, FolderPatch) (Folder, error)
	UpdateFolder(context.Context, string, FolderPatch) (Folder, error)
	DeleteFolder(context.Context, string) error
	Delivery(context.Context, string, string, bool) (Media, error)
}
type Library struct {
	repo   LibraryRepository
	stores Registry
}

func NewLibrary(r LibraryRepository, s Registry) *Library { return &Library{r, s} }
func libraryError(e error) error {
	if e == nil {
		return nil
	}
	var a *apperror.Error
	if errors.As(e, &a) {
		return e
	}
	return internal(e)
}
func validName(n *string) bool {
	return n == nil || (strings.TrimSpace(*n) != "" && len(*n) <= 255 && safeName(*n) == *n)
}
func validParent(p *string) bool { return p == nil || ValidID(*p) }
func (s *Library) List(ctx context.Context, f Filter) (LibraryPage, error) {
	if f.Page == 0 {
		f.Page = 1
	}
	if f.PerPage == 0 {
		f.PerPage = 20
	}
	if f.Page < 1 || f.Page > 10000000 || f.PerPage < 1 || f.PerPage > 100 || !validParent(f.FolderID) || (f.Kind != "" && f.Kind != "image" && f.Kind != "pdf" && f.Kind != "document") || (f.Status != "" && f.Status != "uploading" && f.Status != "processing" && f.Status != "ready" && f.Status != "failed") {
		return LibraryPage{}, Validation()
	}
	items, total, e := s.repo.ListMedia(ctx, f)
	if items == nil {
		items = []Media{}
	}
	return LibraryPage{items, Pagination{f.Page, f.PerPage, total, (total + f.PerPage - 1) / f.PerPage}}, libraryError(e)
}
func (s *Library) Get(ctx context.Context, id string) (Media, error) {
	if !ValidID(id) {
		return Media{}, Validation()
	}
	m, e := s.repo.GetMedia(ctx, id)
	return m, libraryError(e)
}
func (s *Library) Update(ctx context.Context, id string, p Patch) (Media, error) {
	if !ValidID(id) || !validName(p.Name) || !validParent(p.FolderID) || (p.Name == nil && !p.FolderSet) {
		return Media{}, Validation()
	}
	m, e := s.repo.UpdateMedia(ctx, id, p)
	return m, libraryError(e)
}
func (s *Library) Visibility(ctx context.Context, id string, public bool) (Media, error) {
	if !ValidID(id) {
		return Media{}, Validation()
	}
	m, e := s.repo.SetVisibility(ctx, id, public)
	return m, libraryError(e)
}
func (s *Library) Folders(ctx context.Context) ([]Folder, error) {
	f, e := s.repo.ListFolders(ctx)
	if f == nil {
		f = []Folder{}
	}
	return f, libraryError(e)
}
func (s *Library) SaveFolder(ctx context.Context, id string, p FolderPatch) (Folder, error) {
	if !validName(p.Name) || !validParent(p.ParentID) || (id == "" && p.Name == nil) || (id != "" && (!ValidID(id) || (p.Name == nil && !p.ParentSet))) {
		return Folder{}, Validation()
	}
	var f Folder
	var e error
	if id == "" {
		f, e = s.repo.CreateFolder(ctx, p)
	} else {
		f, e = s.repo.UpdateFolder(ctx, id, p)
	}
	return f, libraryError(e)
}
func (s *Library) DeleteFolder(ctx context.Context, id string) error {
	if !ValidID(id) {
		return Validation()
	}
	return libraryError(s.repo.DeleteFolder(ctx, id))
}
func (s *Library) Open(ctx context.Context, id, variant string, public bool) (Media, io.ReadCloser, error) {
	if !ValidID(id) {
		return Media{}, nil, NotFound()
	}
	m, e := s.repo.Delivery(ctx, id, variant, public)
	if e != nil {
		return Media{}, nil, libraryError(e)
	}
	if m.Status != "ready" || (public && m.Visibility != "public") {
		return Media{}, nil, NotFound()
	}
	if m.Bytes < 0 || m.Bytes > MaxFileBytes {
		return Media{}, nil, internal(errors.New("invalid object size"))
	}
	r, e := s.stores.Open(ctx, m)
	if e != nil {
		return Media{}, nil, internal(e)
	}
	return m, r, nil
}

// Delete retains references and stored objects; the repository protects live references.
func (s *Library) Delete(ctx context.Context, id string) error {
	if !ValidID(id) {
		return Validation()
	}
	return libraryError(s.repo.DeleteMedia(ctx, id))
}
