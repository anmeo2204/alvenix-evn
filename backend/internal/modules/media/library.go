package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	ClaimLifecycle(context.Context, string, bool) (LifecycleClaim, error)
	DueMedia(context.Context, int) ([]string, error)
	ListFolders(context.Context) ([]Folder, error)
	CreateFolder(context.Context, FolderPatch) (Folder, error)
	UpdateFolder(context.Context, string, FolderPatch) (Folder, error)
	DeleteFolder(context.Context, string) error
	Delivery(context.Context, string, string, bool) (Media, error)
}

// LifecycleClaim holds the Media row lock until Commit or Close. The repository
// snapshots only persisted original and published variant storage locations.
type LifecycleClaim interface {
	Objects() []Media
	Restore(context.Context) (Media, error)
	Purge(context.Context) error
	Close(context.Context) error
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

// Restore verifies the exact persisted bytes before making a tombstone visible
// again. All checks run while the Media row remains locked.
func (s *Library) Restore(ctx context.Context, id string) (Media, error) {
	if !ValidID(id) {
		return Media{}, Validation()
	}
	claim, e := s.repo.ClaimLifecycle(ctx, id, false)
	if e != nil {
		return Media{}, libraryError(e)
	}
	defer claim.Close(context.WithoutCancel(ctx))
	for _, object := range claim.Objects() {
		store, err := s.stores.Resolve(object.Backend)
		if err != nil {
			return Media{}, libraryError(err)
		}
		present, err := store.Exists(ctx, object.Key)
		if err != nil {
			return Media{}, internal(err)
		}
		if !present {
			return Media{}, Conflict()
		}
		r, err := store.Open(ctx, object.Key)
		if err != nil {
			return Media{}, internal(err)
		}
		hash := sha256.New()
		n, readErr := io.Copy(hash, io.LimitReader(r, MaxFileBytes+1))
		closeErr := r.Close()
		if readErr != nil || closeErr != nil {
			return Media{}, internal(errors.Join(readErr, closeErr))
		}
		if n != object.Bytes || n > MaxFileBytes || hex.EncodeToString(hash.Sum(nil)) != object.Checksum {
			return Media{}, Conflict()
		}
	}
	m, e := claim.Restore(ctx)
	return m, libraryError(e)
}

// Purge processes at most limit due tombstones. Storage failures leave the
// transaction uncommitted so a later operator pass can retry exact keys.
func (s *Library) Purge(ctx context.Context, limit int) (int, error) {
	if limit < 1 || limit > 1000 {
		return 0, Validation()
	}
	ids, e := s.repo.DueMedia(ctx, limit)
	if e != nil {
		return 0, libraryError(e)
	}
	done := 0
	var failures []error
	for _, id := range ids {
		c, cancel := context.WithTimeout(ctx, OperationTimeout)
		claim, err := s.repo.ClaimLifecycle(c, id, true)
		if errors.Is(err, ErrUnavailable) {
			cancel()
			continue
		}
		if err == nil {
			for _, object := range claim.Objects() {
				var store Storage
				store, err = s.stores.Resolve(object.Backend)
				if err != nil {
					break
				}
				if err = store.Delete(c, object.Key); err != nil {
					break
				}
				var exists bool
				exists, err = store.Exists(c, object.Key)
				if err != nil {
					break
				}
				if exists {
					err = errors.New("deleted object still present")
					break
				}
			}
			if err == nil {
				err = claim.Purge(c)
			}
			_ = claim.Close(context.WithoutCancel(c))
			if err == nil {
				done++
			}
		}
		if err != nil {
			failures = append(failures, err)
		}
		cancel()
	}
	return done, libraryError(errors.Join(failures...))
}
