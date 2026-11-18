package content

import (
	"context"
	"errors"

	"golang-core/backend/internal/shared/apperror"
)

// PublicRepository is the read-only view behind the public API. It is separate
// from Repository so the Admin API contract and its fakes stay unchanged.
// Visibility is decided by status = published and a NULL deleted_at only,
// never by scheduled_at.
type PublicRepository interface {
	// ListPublished returns one page of published live entries ordered by
	// published_at DESC, id DESC, plus their total. It fills only Items and
	// Total. page and perPage are already validated.
	ListPublished(ctx context.Context, page, perPage int) (ListResult, error)
	// PublishedBySlug returns ErrNotFound unless a published live entry has
	// exactly this slug.
	PublishedBySlug(ctx context.Context, slug string) (Content, error)
}

// PublicService serves published content to unauthenticated readers.
type PublicService struct {
	repo PublicRepository
}

func NewPublicService(repo PublicRepository) *PublicService { return &PublicService{repo: repo} }

// ListPublished validates page and perPage with the same fields and codes as
// Service.List (min, max) and returns the page with Page, PerPage and
// TotalPages filled in. Items is never nil.
func (s *PublicService) ListPublished(ctx context.Context, page, perPage int) (ListResult, error) {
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
		return ListResult{}, invalid(fields)
	}
	result, err := s.repo.ListPublished(ctx, page, perPage)
	if err != nil {
		return ListResult{}, translate("list published contents", err)
	}
	if result.Items == nil {
		result.Items = []Content{}
	}
	result.Page, result.PerPage = page, perPage
	result.TotalPages = (result.Total + perPage - 1) / perPage
	return result, nil
}

// GetBySlug returns the published live entry with this slug. An empty, too
// long or malformed slug is not found without calling the repository. Every
// miss yields the same NotFound error: default message, no field details.
func (s *PublicService) GetBySlug(ctx context.Context, slug string) (Content, error) {
	if checkSlug(slug) != "" {
		return Content{}, apperror.New(apperror.NotFound, "", ErrNotFound)
	}
	found, err := s.repo.PublishedBySlug(ctx, slug)
	if errors.Is(err, ErrNotFound) {
		return Content{}, apperror.New(apperror.NotFound, "", err)
	}
	if err != nil {
		return Content{}, translate("get published content", err)
	}
	return found, nil
}
