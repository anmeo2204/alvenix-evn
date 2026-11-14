package content

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang-core/backend/internal/shared/apperror"
)

const (
	maxTitleRunes = 255
	maxSlugLength = 255
)

var (
	slugPattern = regexp.MustCompile(`^[a-z0-9-]+$`)
	uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// CreateInput is the client-controlled part of a new entry. Status "" means draft.
type CreateInput struct {
	Title  string
	Slug   string
	Body   string
	Status string
}

type Service struct{ repo Repository }

func NewService(repo Repository) *Service { return &Service{repo: repo} }

func (s *Service) Create(ctx context.Context, in CreateInput) (Content, error) {
	var fields []apperror.FieldError
	title := strings.TrimSpace(in.Title)
	switch {
	case title == "":
		fields = append(fields, apperror.FieldError{Field: "title", Code: "required"})
	case utf8.RuneCountInString(title) > maxTitleRunes:
		fields = append(fields, apperror.FieldError{Field: "title", Code: "max"})
	case strings.ContainsRune(title, 0):
		fields = append(fields, apperror.FieldError{Field: "title", Code: "format"})
	}
	switch {
	case in.Slug == "":
		fields = append(fields, apperror.FieldError{Field: "slug", Code: "required"})
	case len(in.Slug) > maxSlugLength:
		fields = append(fields, apperror.FieldError{Field: "slug", Code: "max"})
	case !slugPattern.MatchString(in.Slug):
		fields = append(fields, apperror.FieldError{Field: "slug", Code: "format"})
	}
	// PostgreSQL text cannot hold NUL; reject it instead of failing with 500.
	if strings.ContainsRune(in.Body, 0) {
		fields = append(fields, apperror.FieldError{Field: "body", Code: "format"})
	}
	status := Status(in.Status)
	if in.Status == "" {
		status = StatusDraft
	} else if !validStatus(status) {
		fields = append(fields, apperror.FieldError{Field: "status", Code: "oneof"})
	}
	if len(fields) > 0 {
		return Content{}, invalid(fields)
	}
	created, err := s.repo.Create(ctx, Content{Title: title, Slug: in.Slug, Body: in.Body, Status: status})
	if err != nil {
		return Content{}, translate("create content", err)
	}
	return created, nil
}

func (s *Service) Get(ctx context.Context, id string) (Content, error) {
	if !uuidPattern.MatchString(id) {
		return Content{}, invalid([]apperror.FieldError{{Field: "id", Code: "uuid"}})
	}
	found, err := s.repo.ByID(ctx, strings.ToLower(id))
	if err != nil {
		return Content{}, translate("get content", err)
	}
	return found, nil
}

// List validates params (zero values are invalid; callers pass defaults
// explicitly) and returns the page with total and total_pages filled in.
func (s *Service) List(ctx context.Context, p ListParams) (ListResult, error) {
	var fields []apperror.FieldError
	switch {
	case p.Page < 1:
		fields = append(fields, apperror.FieldError{Field: "page", Code: "min"})
	case p.Page > MaxPage:
		fields = append(fields, apperror.FieldError{Field: "page", Code: "max"})
	}
	switch {
	case p.PerPage < 1:
		fields = append(fields, apperror.FieldError{Field: "per_page", Code: "min"})
	case p.PerPage > MaxPerPage:
		fields = append(fields, apperror.FieldError{Field: "per_page", Code: "max"})
	}
	if p.Sort != SortCreatedAt && p.Sort != SortUpdatedAt && p.Sort != SortTitle {
		fields = append(fields, apperror.FieldError{Field: "sort", Code: "oneof"})
	}
	if p.Order != OrderAsc && p.Order != OrderDesc {
		fields = append(fields, apperror.FieldError{Field: "order", Code: "oneof"})
	}
	if p.Status != "" && !validStatus(p.Status) {
		fields = append(fields, apperror.FieldError{Field: "status", Code: "oneof"})
	}
	if len(fields) > 0 {
		return ListResult{}, invalid(fields)
	}
	result, err := s.repo.List(ctx, p)
	if err != nil {
		return ListResult{}, translate("list contents", err)
	}
	if result.Items == nil {
		result.Items = []Content{}
	}
	result.Page, result.PerPage = p.Page, p.PerPage
	result.TotalPages = (result.Total + p.PerPage - 1) / p.PerPage
	return result, nil
}

func validStatus(s Status) bool { return s == StatusDraft || s == StatusPublished }

func invalid(fields []apperror.FieldError) *apperror.Error {
	err := apperror.New(apperror.Validation, "", nil)
	err.Fields = fields
	return err
}

// translate maps sentinels to application errors. The public messages are
// fixed strings; the cause stays available for errors.Is/As only.
func translate(operation string, err error) error {
	switch {
	case errors.Is(err, ErrNotFound):
		return apperror.New(apperror.NotFound, "Content not found", err)
	case errors.Is(err, ErrSlugExists):
		return apperror.New(apperror.Conflict, "Slug already exists", err)
	default:
		return apperror.New(apperror.Internal, "", fmt.Errorf("%s: %w", operation, err))
	}
}
