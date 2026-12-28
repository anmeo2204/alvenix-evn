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

// ErrReferenced is returned by Purge when media still references the entry.
var ErrReferenced = errors.New("content is still referenced")

// ErrInvalidState is returned by a lifecycle transition when the live entry
// exists but its current status is not a valid source for that transition.
var ErrInvalidState = errors.New("content status does not allow this transition")

type Status string

// The List filter and a PATCH status check accept all four statuses
// (validStatus). POST creates drafts only; every other status is reached
// through the lifecycle transitions.
const (
	StatusDraft     Status = "draft"
	StatusScheduled Status = "scheduled"
	StatusPublished Status = "published"
	StatusArchived  Status = "archived"
)

// Transition is one lifecycle action on an existing entry.
type Transition string

const (
	TransitionPublish        Transition = "publish"
	TransitionSchedule       Transition = "schedule"
	TransitionCancelSchedule Transition = "cancel-schedule"
	TransitionUnpublish      Transition = "unpublish"
	TransitionArchive        Transition = "archive"
	TransitionRestore        Transition = "restore"
)

// transitionSources is the only definition of which statuses each transition
// may start from. Service and repositories both read it through Sources.
var transitionSources = map[Transition][]Status{
	TransitionPublish:        {StatusDraft, StatusScheduled},
	TransitionSchedule:       {StatusDraft, StatusScheduled},
	TransitionCancelSchedule: {StatusScheduled},
	TransitionUnpublish:      {StatusPublished},
	TransitionArchive:        {StatusDraft, StatusScheduled, StatusPublished},
	TransitionRestore:        {StatusArchived},
}

// Sources returns the statuses the transition may start from, or nil for an
// unknown transition. The slice is a copy.
func (t Transition) Sources() []Status {
	return append([]Status(nil), transitionSources[t]...)
}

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

// Content is one entry. ScheduledAt is set exactly when Status is scheduled
// and PublishedAt exactly when it is published (UTC). The Admin API exposes
// both through contenthttp, not through the JSON tags below.
type Content struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Slug        string     `json:"slug"`
	Body        string     `json:"body"`
	Status      Status     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	ScheduledAt *time.Time `json:"-"`
	PublishedAt *time.Time `json:"-"`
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

// DeletedContent is a soft-deleted entry as the deleted list shows it.
type DeletedContent struct {
	Content
	DeletedAt time.Time
}

// DeletedListResult is returned by Service.ListDeleted with every field set. A
// Repository fills only Items and Total.
type DeletedListResult struct {
	Items      []DeletedContent
	Page       int
	PerPage    int
	Total      int
	TotalPages int
}

// UpdateParams are validated and normalized by Service.Update. A nil field is
// not sent and keeps its stored value. Service.Update never sets Status: it
// only compares a sent status with the stored one, so the lifecycle columns
// change through the transitions only.
type UpdateParams struct {
	Title  *string
	Slug   *string
	Body   *string
	Status *string
}

// Soft-deleted entries are invisible to every Repository method except Create,
// which still reserves their slug, and Undelete, Purge and ListDeleted, which
// act on them only.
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

	// Lifecycle transitions. Each is one conditional write on the live row and
	// returns the stored row after the change with a new updated_at. The source
	// statuses and metadata changes follow the lifecycle transition table:
	// Publish (draft, scheduled -> published), CancelSchedule (scheduled ->
	// draft), Unpublish (published -> draft), Archive (draft, scheduled,
	// published -> archived), Restore (archived -> draft), Schedule (draft,
	// scheduled -> scheduled at the given time). Every method returns
	// ErrNotFound when no live row matches, even if the status would also be
	// wrong, and ErrInvalidState when the live row's status is not a source
	// for the transition; in both cases the row is unchanged.
	Publish(ctx context.Context, id string) (Content, error)
	Schedule(ctx context.Context, id string, at time.Time) (Content, error)
	CancelSchedule(ctx context.Context, id string) (Content, error)
	Unpublish(ctx context.Context, id string) (Content, error)
	Archive(ctx context.Context, id string) (Content, error)
	Restore(ctx context.Context, id string) (Content, error)

	// Undelete clears deleted_at of a soft-deleted row, keeps status and the
	// lifecycle times, sets updated_at and returns the row. Returns ErrNotFound
	// when no soft-deleted row matches (including a live one).
	Undelete(ctx context.Context, id string) (Content, error)
	// Purge permanently removes a soft-deleted row (category and tag links
	// cascade). Returns ErrNotFound when no soft-deleted row matches and
	// ErrReferenced, leaving the row, when media still references it.
	Purge(ctx context.Context, id string) error
	// ListDeleted returns one page of soft-deleted rows, newest deleted_at
	// first (ID as tie-breaker), plus the total count.
	ListDeleted(ctx context.Context, page, perPage int) (DeletedListResult, error)
}
