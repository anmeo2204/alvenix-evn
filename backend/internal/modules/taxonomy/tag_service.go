package taxonomy

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"golang-core/backend/internal/shared/apperror"
)

// TagInput is the client-controlled part of a new tag.
type TagInput struct {
	Name string
	Slug string
}

// TagPage is one page of tags with every field set.
type TagPage struct {
	Items      []Tag
	Page       int
	PerPage    int
	Total      int
	TotalPages int
}

// TagService owns the validation and error mapping of the tag routes. It has
// no HTTP dependency.
type TagService struct{ repo Repository }

func NewTagService(repo Repository) *TagService { return &TagService{repo: repo} }

// Create validates the input and stores the tag.
func (s *TagService) Create(ctx context.Context, in TagInput) (Tag, error) {
	var fields []apperror.FieldError
	name, code := checkName(in.Name)
	fields = appendField(fields, "name", code)
	fields = appendField(fields, "slug", checkSlug(in.Slug))
	if len(fields) > 0 {
		return Tag{}, invalid(fields)
	}
	created, err := s.repo.CreateTag(ctx, Tag{Name: name, Slug: in.Slug})
	if err != nil {
		return Tag{}, translateTag("create tag", err)
	}
	return created, nil
}

// Get returns one tag.
func (s *TagService) Get(ctx context.Context, id string) (Tag, error) {
	if !uuidPattern.MatchString(id) {
		return Tag{}, invalidID()
	}
	found, err := s.repo.TagByID(ctx, strings.ToLower(id))
	if err != nil {
		return Tag{}, translateTag("get tag", err)
	}
	return found, nil
}

// List validates page and per_page (callers pass defaults explicitly) and
// returns the page with total and total_pages filled in.
func (s *TagService) List(ctx context.Context, page, perPage int) (TagPage, error) {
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
		return TagPage{}, invalid(fields)
	}
	items, total, err := s.repo.ListTags(ctx, perPage, (page-1)*perPage)
	if err != nil {
		return TagPage{}, translateTag("list tags", err)
	}
	if items == nil {
		items = []Tag{}
	}
	return TagPage{
		Items: items, Page: page, PerPage: perPage, Total: total,
		TotalPages: (total + perPage - 1) / perPage,
	}, nil
}

// Update applies the fields that are set with the same rules and codes as
// Create. At least one field must be set.
func (s *TagService) Update(ctx context.Context, id string, in TagUpdate) (Tag, error) {
	if !uuidPattern.MatchString(id) {
		return Tag{}, invalidID()
	}
	if in.Name == nil && in.Slug == nil {
		return Tag{}, invalid(nil)
	}
	var fields []apperror.FieldError
	var update TagUpdate
	if in.Name != nil {
		name, code := checkName(*in.Name)
		fields = appendField(fields, "name", code)
		update.Name = &name
	}
	if in.Slug != nil {
		fields = appendField(fields, "slug", checkSlug(*in.Slug))
		update.Slug = in.Slug
	}
	if len(fields) > 0 {
		return Tag{}, invalid(fields)
	}
	updated, err := s.repo.UpdateTag(ctx, strings.ToLower(id), update)
	if err != nil {
		return Tag{}, translateTag("update tag", err)
	}
	return updated, nil
}

// Delete removes a tag together with its content links.
func (s *TagService) Delete(ctx context.Context, id string) error {
	if !uuidPattern.MatchString(id) {
		return invalidID()
	}
	if err := s.repo.DeleteTag(ctx, strings.ToLower(id)); err != nil {
		return translateTag("delete tag", err)
	}
	return nil
}

// translateTag maps repository sentinels to application errors. The public
// messages are fixed strings; the cause stays available for errors.Is/As only.
func translateTag(operation string, err error) error {
	switch {
	case errors.Is(err, ErrTagNotFound):
		return apperror.New(apperror.NotFound, "Tag not found", err)
	case errors.Is(err, ErrTagSlugTaken):
		return apperror.New(apperror.Conflict, "Slug already exists", err)
	default:
		return apperror.New(apperror.Internal, "", fmt.Errorf("%s: %w", operation, err))
	}
}
