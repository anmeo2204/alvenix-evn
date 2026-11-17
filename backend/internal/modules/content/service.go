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

// UpdateInput carries the fields a PATCH sent; nil means not sent. Status ""
// is a sent value and is rejected, unlike in CreateInput.
type UpdateInput struct {
	Title  *string
	Slug   *string
	Body   *string
	Status *string
}

func (s *Service) Create(ctx context.Context, in CreateInput) (Content, error) {
	var fields []apperror.FieldError
	title, code := checkTitle(in.Title)
	fields = appendField(fields, "title", code)
	fields = appendField(fields, "slug", checkSlug(in.Slug))
	fields = appendField(fields, "body", checkBody(in.Body))
	status := Status(in.Status)
	if in.Status == "" {
		status = StatusDraft
	} else {
		fields = appendField(fields, "status", checkStatus(in.Status))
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

// Update applies the sent fields with the same rules and codes as Create. At
// least one field must be sent.
func (s *Service) Update(ctx context.Context, id string, in UpdateInput) (Content, error) {
	if !uuidPattern.MatchString(id) {
		return Content{}, invalid([]apperror.FieldError{{Field: "id", Code: "uuid"}})
	}
	if in.Title == nil && in.Slug == nil && in.Body == nil && in.Status == nil {
		return Content{}, invalid(nil)
	}
	var fields []apperror.FieldError
	var params UpdateParams
	if in.Title != nil {
		title, code := checkTitle(*in.Title)
		fields = appendField(fields, "title", code)
		params.Title = &title
	}
	if in.Slug != nil {
		fields = appendField(fields, "slug", checkSlug(*in.Slug))
		params.Slug = in.Slug
	}
	if in.Body != nil {
		fields = appendField(fields, "body", checkBody(*in.Body))
		params.Body = in.Body
	}
	if in.Status != nil {
		fields = appendField(fields, "status", checkStatus(*in.Status))
		params.Status = in.Status
	}
	if len(fields) > 0 {
		return Content{}, invalid(fields)
	}
	updated, err := s.repo.Update(ctx, strings.ToLower(id), params)
	if err != nil {
		return Content{}, translate("update content", err)
	}
	return updated, nil
}

// Delete soft-deletes the entry. A missing or already deleted entry is not found.
func (s *Service) Delete(ctx context.Context, id string) error {
	if !uuidPattern.MatchString(id) {
		return invalid([]apperror.FieldError{{Field: "id", Code: "uuid"}})
	}
	if err := s.repo.Delete(ctx, strings.ToLower(id)); err != nil {
		return translate("delete content", err)
	}
	return nil
}

// The check functions hold the field rules shared by Create and Update. They
// return an error code, or "" when the value is acceptable.

// checkTitle returns the trimmed title that must be stored.
func checkTitle(raw string) (title, code string) {
	title = strings.TrimSpace(raw)
	switch {
	case title == "":
		return title, "required"
	case utf8.RuneCountInString(title) > maxTitleRunes:
		return title, "max"
	case strings.ContainsRune(title, 0):
		return title, "format"
	}
	return title, ""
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

// checkBody rejects NUL: PostgreSQL text cannot hold it, so reject instead of
// failing with 500.
func checkBody(body string) string {
	if strings.ContainsRune(body, 0) {
		return "format"
	}
	return ""
}

func checkStatus(status string) string {
	if !validStatus(Status(status)) {
		return "oneof"
	}
	return ""
}

func appendField(fields []apperror.FieldError, field, code string) []apperror.FieldError {
	if code == "" {
		return fields
	}
	return append(fields, apperror.FieldError{Field: field, Code: code})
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
	if p.CategoryID != "" && !uuidPattern.MatchString(p.CategoryID) {
		fields = append(fields, apperror.FieldError{Field: "category_id", Code: "uuid"})
	}
	if p.TagID != "" && !uuidPattern.MatchString(p.TagID) {
		fields = append(fields, apperror.FieldError{Field: "tag_id", Code: "uuid"})
	}
	if len(fields) > 0 {
		return ListResult{}, invalid(fields)
	}
	p.CategoryID, p.TagID = strings.ToLower(p.CategoryID), strings.ToLower(p.TagID)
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
