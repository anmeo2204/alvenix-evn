package taxonomy

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"golang-core/backend/internal/shared/apperror"
)

// ContentLinkService owns the validation and error mapping of the routes that
// read and replace the categories and tags of one content entry. It has no
// HTTP dependency and does not import the content module.
type ContentLinkService struct{ repo Repository }

func NewContentLinkService(repo Repository) *ContentLinkService {
	return &ContentLinkService{repo: repo}
}

// Categories returns the categories linked to the content, ordered by name,
// id. The result is never nil.
func (s *ContentLinkService) Categories(ctx context.Context, contentID string) ([]Category, error) {
	if !uuidPattern.MatchString(contentID) {
		return nil, invalidID()
	}
	found, err := s.repo.CategoriesOfContent(ctx, strings.ToLower(contentID))
	if err != nil {
		return nil, translateLink("list content categories", "categories", ErrCategoryRefNotFound, err)
	}
	if found == nil {
		found = []Category{}
	}
	return found, nil
}

// Tags returns the tags linked to the content, ordered by name, id. The result
// is never nil.
func (s *ContentLinkService) Tags(ctx context.Context, contentID string) ([]Tag, error) {
	if !uuidPattern.MatchString(contentID) {
		return nil, invalidID()
	}
	found, err := s.repo.TagsOfContent(ctx, strings.ToLower(contentID))
	if err != nil {
		return nil, translateLink("list content tags", "tags", ErrTagRefNotFound, err)
	}
	if found == nil {
		found = []Tag{}
	}
	return found, nil
}

// SetCategories makes ids the complete category set of the content. An empty
// list removes every link.
func (s *ContentLinkService) SetCategories(ctx context.Context, contentID string, ids []string) ([]Category, error) {
	if !uuidPattern.MatchString(contentID) {
		return nil, invalidID()
	}
	normalized, err := normalizeLinkIDs("categories", ids)
	if err != nil {
		return nil, err
	}
	set, err := s.repo.ReplaceContentCategories(ctx, strings.ToLower(contentID), normalized)
	if err != nil {
		return nil, translateLink("replace content categories", "categories", ErrCategoryRefNotFound, err)
	}
	if set == nil {
		set = []Category{}
	}
	return set, nil
}

// SetTags makes ids the complete tag set of the content. An empty list removes
// every link.
func (s *ContentLinkService) SetTags(ctx context.Context, contentID string, ids []string) ([]Tag, error) {
	if !uuidPattern.MatchString(contentID) {
		return nil, invalidID()
	}
	normalized, err := normalizeLinkIDs("tags", ids)
	if err != nil {
		return nil, err
	}
	set, err := s.repo.ReplaceContentTags(ctx, strings.ToLower(contentID), normalized)
	if err != nil {
		return nil, translateLink("replace content tags", "tags", ErrTagRefNotFound, err)
	}
	if set == nil {
		set = []Tag{}
	}
	return set, nil
}

// normalizeLinkIDs lowercases the ids and returns them in the given order,
// never nil. The field gets one code: uuid when any id is malformed, otherwise
// unique when two ids are equal after lowercasing.
func normalizeLinkIDs(field string, ids []string) ([]string, error) {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if !uuidPattern.MatchString(id) {
			return nil, invalid([]apperror.FieldError{{Field: field, Code: "uuid"}})
		}
		out = append(out, strings.ToLower(id))
	}
	seen := make(map[string]struct{}, len(out))
	for _, id := range out {
		if _, dup := seen[id]; dup {
			return nil, invalid([]apperror.FieldError{{Field: field, Code: "unique"}})
		}
		seen[id] = struct{}{}
	}
	return out, nil
}

// translateLink maps repository sentinels to application errors. ref is the
// "referenced row not found" sentinel of the field, reported as code exists.
// The public messages are fixed strings; the cause stays available for
// errors.Is/As only.
func translateLink(operation, field string, ref, err error) error {
	switch {
	case errors.Is(err, ErrContentNotFound):
		return apperror.New(apperror.NotFound, "Content not found", err)
	case errors.Is(err, ref):
		missing := invalid([]apperror.FieldError{{Field: field, Code: "exists"}})
		missing.Cause = err
		return missing
	default:
		return apperror.New(apperror.Internal, "", fmt.Errorf("%s: %w", operation, err))
	}
}
