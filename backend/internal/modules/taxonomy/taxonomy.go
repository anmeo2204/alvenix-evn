// Package taxonomy owns categories (a hierarchy), tags and the links between
// them and content: types, sentinel errors and the repository contract. It has
// no HTTP, Gin or pgx dependency.
package taxonomy

import (
	"context"
	"errors"
	"time"
)

var (
	ErrCategoryNotFound    = errors.New("category not found")
	ErrTagNotFound         = errors.New("tag not found")
	ErrCategorySlugTaken   = errors.New("category slug already exists")
	ErrTagSlugTaken        = errors.New("tag slug already exists")
	ErrParentNotFound      = errors.New("parent category not found")
	ErrCycle               = errors.New("category parent would create a cycle")
	ErrCategoryHasChildren = errors.New("category has children")
	ErrContentNotFound     = errors.New("content not found")
	ErrCategoryRefNotFound = errors.New("referenced category not found")
	ErrTagRefNotFound      = errors.New("referenced tag not found")
)

// Category is one node of the category hierarchy. ParentID is nil for a root.
type Category struct {
	ID       string
	Name     string
	Slug     string
	ParentID *string
	// SortOrder orders siblings (same parent), ascending; ties fall back to name.
	SortOrder int
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Tag struct {
	ID        string
	Name      string
	Slug      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ParentChange is the tri-state parent_id of a category update: Set false
// keeps the stored parent, Set true with a nil ID makes the category a root,
// Set true with an ID moves it under that category.
type ParentChange struct {
	Set bool
	ID  *string
}

// CategoryUpdate changes only the fields that are set; a nil Name or Slug
// keeps the stored value.
type CategoryUpdate struct {
	Name   *string
	Slug   *string
	Parent ParentChange
}

// MoveDirection says which neighbour MoveCategory swaps with.
type MoveDirection string

const (
	MoveUp   MoveDirection = "up"
	MoveDown MoveDirection = "down"
)

// TagUpdate changes only the non-nil fields.
type TagUpdate struct {
	Name *string
	Slug *string
}

// Repository callers pass normalized input: lowercase, valid UUID ids and no
// duplicate ids in a link list. The repository does not re-validate them.
type Repository interface {
	// CreateCategory inserts the category at the end of its level; the database generates ID and both
	// timestamps. Returns ErrCategorySlugTaken on a duplicate slug and
	// ErrParentNotFound when ParentID names no category.
	CreateCategory(context.Context, Category) (Category, error)
	// CategoryByID returns ErrCategoryNotFound when no row matches.
	CategoryByID(context.Context, string) (Category, error)
	// ListCategories returns one page ordered by name (C collation), id, and
	// the total number of categories.
	ListCategories(ctx context.Context, limit, offset int) ([]Category, int, error)
	// AllCategories returns every category ordered by (sort_order, name, id), to
	// build a tree whose levels are in manual order.
	AllCategories(context.Context) ([]Category, error)
	// UpdateCategory applies the update, sets updated_at and returns the stored
	// row. Returns ErrCategoryNotFound, ErrCategorySlugTaken (a slug equal to
	// the row's own slug is not a conflict), ErrParentNotFound, or ErrCycle
	// when the new parent is the category itself or one of its descendants.
	UpdateCategory(ctx context.Context, id string, u CategoryUpdate) (Category, error)
	// MoveCategory swaps the category with its neighbour in the same level
	// (same parent) and returns the stored row. At the edge of the level it
	// changes nothing. Returns ErrCategoryNotFound.
	MoveCategory(ctx context.Context, id string, dir MoveDirection) (Category, error)
	// DeleteCategory returns ErrCategoryNotFound or, while children exist,
	// ErrCategoryHasChildren. Links to content are removed with the category.
	DeleteCategory(ctx context.Context, id string) error

	CreateTag(context.Context, Tag) (Tag, error)
	TagByID(context.Context, string) (Tag, error)
	ListTags(ctx context.Context, limit, offset int) ([]Tag, int, error)
	UpdateTag(ctx context.Context, id string, u TagUpdate) (Tag, error)
	// DeleteTag removes the tag and its links to content.
	DeleteTag(ctx context.Context, id string) error

	// CategoriesOfContent and TagsOfContent return the links of a live content
	// ordered by name (C collation), id, or ErrContentNotFound when the
	// content does not exist or is soft-deleted.
	CategoriesOfContent(ctx context.Context, contentID string) ([]Category, error)
	TagsOfContent(ctx context.Context, contentID string) ([]Tag, error)
	// ReplaceContentCategories makes ids the complete category set of the
	// content in one transaction (an empty list removes every link) and returns
	// the set. The content is checked first: ErrContentNotFound wins over
	// ErrCategoryRefNotFound. It never writes the contents table.
	ReplaceContentCategories(ctx context.Context, contentID string, ids []string) ([]Category, error)
	// ReplaceContentTags works like ReplaceContentCategories for tags and
	// reports ErrTagRefNotFound.
	ReplaceContentTags(ctx context.Context, contentID string, ids []string) ([]Tag, error)
}
