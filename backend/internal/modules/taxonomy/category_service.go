package taxonomy

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang-core/backend/internal/shared/apperror"
)

// List limits and defaults, the same values as content.List.
const (
	DefaultPage    = 1
	MaxPage        = 10_000_000
	DefaultPerPage = 20
	MaxPerPage     = 100
)

const (
	maxNameRunes  = 255
	maxSlugLength = 255
)

var (
	slugPattern = regexp.MustCompile(`^[a-z0-9-]+$`)
	uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// CategoryInput is the client-controlled part of a new category. A nil
// ParentID creates a root.
type CategoryInput struct {
	Name     string
	Slug     string
	ParentID *string
}

// CategoryPage is one page of categories with every field set.
type CategoryPage struct {
	Items      []Category
	Page       int
	PerPage    int
	Total      int
	TotalPages int
}

// CategoryNode is a category with its children. Children is never nil.
type CategoryNode struct {
	Category Category
	Children []*CategoryNode
}

// CategoryService owns the validation and error mapping of the category
// routes. It has no HTTP dependency.
type CategoryService struct{ repo Repository }

func NewCategoryService(repo Repository) *CategoryService { return &CategoryService{repo: repo} }

// Create validates the input and stores the category.
func (s *CategoryService) Create(ctx context.Context, in CategoryInput) (Category, error) {
	var fields []apperror.FieldError
	name, code := checkName(in.Name)
	fields = appendField(fields, "name", code)
	fields = appendField(fields, "slug", checkSlug(in.Slug))
	parent, code := checkParent(in.ParentID)
	fields = appendField(fields, "parent_id", code)
	if len(fields) > 0 {
		return Category{}, invalid(fields)
	}
	created, err := s.repo.CreateCategory(ctx, Category{Name: name, Slug: in.Slug, ParentID: parent})
	if err != nil {
		return Category{}, translateCategory("create category", err)
	}
	return created, nil
}

// Get returns one category.
func (s *CategoryService) Get(ctx context.Context, id string) (Category, error) {
	if !uuidPattern.MatchString(id) {
		return Category{}, invalidID()
	}
	found, err := s.repo.CategoryByID(ctx, strings.ToLower(id))
	if err != nil {
		return Category{}, translateCategory("get category", err)
	}
	return found, nil
}

// List validates page and per_page (callers pass defaults explicitly) and
// returns the page with total and total_pages filled in.
func (s *CategoryService) List(ctx context.Context, page, perPage int) (CategoryPage, error) {
	var fields []apperror.FieldError
	switch {
	case page < 1:
		fields = append(fields, apperror.FieldError{Field: "page", Code: "min"})
	case page > MaxPage:
		fields = append(fields, apperror.FieldError{Field: "page", Code: "max"})
	}
	switch {
	case perPage < 1:
		fields = append(fields, apperror.FieldError{Field: "per_page", Code: "min"})
	case perPage > MaxPerPage:
		fields = append(fields, apperror.FieldError{Field: "per_page", Code: "max"})
	}
	if len(fields) > 0 {
		return CategoryPage{}, invalid(fields)
	}
	items, total, err := s.repo.ListCategories(ctx, perPage, (page-1)*perPage)
	if err != nil {
		return CategoryPage{}, translateCategory("list categories", err)
	}
	if items == nil {
		items = []Category{}
	}
	return CategoryPage{
		Items: items, Page: page, PerPage: perPage, Total: total,
		TotalPages: (total + perPage - 1) / perPage,
	}, nil
}

// Tree returns every category as a forest. Roots and the children of each node
// keep the repository order (sort_order, name, id). It is built without recursion, so the
// depth is not limited by the stack. No categories give an empty, non-nil slice.
func (s *CategoryService) Tree(ctx context.Context) ([]*CategoryNode, error) {
	all, err := s.repo.AllCategories(ctx)
	if err != nil {
		return nil, translateCategory("list category tree", err)
	}
	nodes := make(map[string]*CategoryNode, len(all))
	for _, c := range all {
		nodes[c.ID] = &CategoryNode{Category: c, Children: []*CategoryNode{}}
	}
	roots := []*CategoryNode{}
	for _, c := range all {
		node := nodes[c.ID]
		if c.ParentID != nil {
			if parent, ok := nodes[*c.ParentID]; ok {
				parent.Children = append(parent.Children, node)
				continue
			}
		}
		roots = append(roots, node)
	}
	return roots, nil
}

// Update applies the fields that are set with the same rules and codes as
// Create. At least one field must be set. A parent that is the category itself
// or one of its descendants is reported by the repository as a conflict.
func (s *CategoryService) Update(ctx context.Context, id string, in CategoryUpdate) (Category, error) {
	if !uuidPattern.MatchString(id) {
		return Category{}, invalidID()
	}
	if in.Name == nil && in.Slug == nil && !in.Parent.Set {
		return Category{}, invalid(nil)
	}
	var fields []apperror.FieldError
	var update CategoryUpdate
	if in.Name != nil {
		name, code := checkName(*in.Name)
		fields = appendField(fields, "name", code)
		update.Name = &name
	}
	if in.Slug != nil {
		fields = appendField(fields, "slug", checkSlug(*in.Slug))
		update.Slug = in.Slug
	}
	if in.Parent.Set {
		parent, code := checkParent(in.Parent.ID)
		fields = appendField(fields, "parent_id", code)
		update.Parent = ParentChange{Set: true, ID: parent}
	}
	if len(fields) > 0 {
		return Category{}, invalid(fields)
	}
	updated, err := s.repo.UpdateCategory(ctx, strings.ToLower(id), update)
	if err != nil {
		return Category{}, translateCategory("update category", err)
	}
	return updated, nil
}

// Move swaps the category with its neighbour in the same level.
func (s *CategoryService) Move(ctx context.Context, id string, dir MoveDirection) (Category, error) {
	if !uuidPattern.MatchString(id) {
		return Category{}, invalidID()
	}
	if dir != MoveUp && dir != MoveDown {
		return Category{}, invalid([]apperror.FieldError{{Field: "direction", Code: "format"}})
	}
	moved, err := s.repo.MoveCategory(ctx, strings.ToLower(id), dir)
	if err != nil {
		return Category{}, translateCategory("move category", err)
	}
	return moved, nil
}

// Delete removes a category that has no children.
func (s *CategoryService) Delete(ctx context.Context, id string) error {
	if !uuidPattern.MatchString(id) {
		return invalidID()
	}
	if err := s.repo.DeleteCategory(ctx, strings.ToLower(id)); err != nil {
		return translateCategory("delete category", err)
	}
	return nil
}

// checkName returns the trimmed name that must be stored and an error code, or
// "" when the name is acceptable.
func checkName(raw string) (name, code string) {
	name = strings.TrimSpace(raw)
	switch {
	case name == "":
		return name, "required"
	case utf8.RuneCountInString(name) > maxNameRunes:
		return name, "max"
	case strings.ContainsRune(name, 0):
		return name, "format"
	}
	return name, ""
}

func checkSlug(slug string) string {
	switch {
	case slug == "":
		return "required"
	case len(slug) > maxSlugLength:
		return "max"
	case !slugPattern.MatchString(slug):
		return "format"
	}
	return ""
}

// checkParent returns the lowercase parent id, or nil for a root.
func checkParent(raw *string) (*string, string) {
	if raw == nil {
		return nil, ""
	}
	if !uuidPattern.MatchString(*raw) {
		return nil, "uuid"
	}
	id := strings.ToLower(*raw)
	return &id, ""
}

func appendField(fields []apperror.FieldError, field, code string) []apperror.FieldError {
	if code == "" {
		return fields
	}
	return append(fields, apperror.FieldError{Field: field, Code: code})
}

func invalid(fields []apperror.FieldError) *apperror.Error {
	err := apperror.New(apperror.Validation, "", nil)
	err.Fields = fields
	return err
}

func invalidID() *apperror.Error {
	return invalid([]apperror.FieldError{{Field: "id", Code: "uuid"}})
}

// translateCategory maps repository sentinels to application errors. The
// public messages are fixed strings; the cause stays available for
// errors.Is/As only.
func translateCategory(operation string, err error) error {
	switch {
	case errors.Is(err, ErrCategoryNotFound):
		return apperror.New(apperror.NotFound, "Category not found", err)
	case errors.Is(err, ErrParentNotFound):
		invalidParent := invalid([]apperror.FieldError{{Field: "parent_id", Code: "exists"}})
		invalidParent.Cause = err
		return invalidParent
	case errors.Is(err, ErrCycle):
		return apperror.New(apperror.Conflict, "Category cannot be moved under itself or its descendants", err)
	case errors.Is(err, ErrCategorySlugTaken):
		return apperror.New(apperror.Conflict, "Slug already exists", err)
	case errors.Is(err, ErrCategoryHasChildren):
		return apperror.New(apperror.Conflict, "Category has children", err)
	default:
		return apperror.New(apperror.Internal, "", fmt.Errorf("%s: %w", operation, err))
	}
}
