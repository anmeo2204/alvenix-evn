// Package content owns CMS content entries: types, validation and the
// repository contract. It has no HTTP, Gin or pgx dependency.
package content

import (
	"context"
	"errors"
	"time"
)

var ErrNotFound = errors.New("content not found")
var ErrSlugExists = errors.New("content slug already exists")

type Status string

const (
	StatusDraft     Status = "draft"
	StatusPublished Status = "published"
)

// Sort fields and orders accepted by List. Repositories must map them to fixed
// SQL fragments and reject anything else.
const (
	SortCreatedAt = "created_at"
	SortUpdatedAt = "updated_at"
	SortTitle     = "title"
	OrderAsc      = "asc"
	OrderDesc     = "desc"
)

// List limits and defaults.
const (
	DefaultPage    = 1
	MaxPage        = 10_000_000
	DefaultPerPage = 20
	MaxPerPage     = 100
)

type Content struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Slug      string    `json:"slug"`
	Body      string    `json:"body"`
	Status    Status    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ListParams are validated by Service.List. Status "" means no filter. A
// non-empty CategoryID or TagID keeps only entries linked directly to that
// category or tag (never to a descendant category); "" means no filter.
// Service.List passes both lowercase to the repository.
type ListParams struct {
	Page       int
	PerPage    int
	Sort       string
	Order      string
	Status     Status
	CategoryID string
	TagID      string
}

// ListResult is returned by Service.List with every field set. A Repository
// fills only Items and Total.
type ListResult struct {
	Items      []Content
	Page       int
	PerPage    int
	Total      int
	TotalPages int
}

// UpdateParams are validated and normalized by Service.Update. A nil field is
// not sent and keeps its stored value.
type UpdateParams struct {
	Title  *string
	Slug   *string
	Body   *string
	Status *string
}

// Soft-deleted entries are invisible to every Repository method except Create,
// which still reserves their slug.
type Repository interface {
	// Create inserts the entry. The database generates ID and both timestamps;
	// the returned Content carries them. Returns ErrSlugExists on duplicate slug,
	// including the slug of a soft-deleted entry.
	Create(context.Context, Content) (Content, error)
	// ByID returns ErrNotFound when no live row matches.
	ByID(context.Context, string) (Content, error)
	// List returns one page of live rows ordered by the sort field and order,
	// with ID as tie-breaker in the same direction, plus the live total count
	// for the filter.
	List(context.Context, ListParams) (ListResult, error)
	// Update changes only the non-nil fields of the live row, sets updated_at
	// and returns the stored row. Returns ErrNotFound when no live row matches
	// and ErrSlugExists when the slug belongs to another row.
	Update(ctx context.Context, id string, p UpdateParams) (Content, error)
	// Delete soft-deletes the live row without touching updated_at. Returns
	// ErrNotFound when no live row matches.
	Delete(ctx context.Context, id string) error
}
