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

// ListParams are validated by Service.List. Status "" means no filter.
type ListParams struct {
	Page    int
	PerPage int
	Sort    string
	Order   string
	Status  Status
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

type Repository interface {
	// Create inserts the entry. The database generates ID and both timestamps;
	// the returned Content carries them. Returns ErrSlugExists on duplicate slug.
	Create(context.Context, Content) (Content, error)
	// ByID returns ErrNotFound when no row matches.
	ByID(context.Context, string) (Content, error)
	// List returns one page ordered by the sort field and order, with ID as
	// tie-breaker in the same direction, plus the total count for the filter.
	List(context.Context, ListParams) (ListResult, error)
}
