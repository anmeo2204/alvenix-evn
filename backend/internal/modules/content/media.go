package content

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"golang-core/backend/internal/shared/apperror"
)

var ErrMediaNotFound = errors.New("referenced media not found")
var ErrMediaUnavailable = errors.New("referenced media is not public and ready")

type MediaReference struct {
	MediaID  string `json:"media_id"`
	Role     string `json:"role"`
	Position int    `json:"position"`
}

type MediaRepository interface {
	GetMedia(context.Context, string) ([]MediaReference, error)
	ReplaceMedia(context.Context, string, []MediaReference) ([]MediaReference, error)
}

// Managed tokens start at a text/markup boundary, never inside another URL.
// The original body is never rewritten.
var managedToken = regexp.MustCompile(`(^|[\s<>"'\x60\[\](){}])(media://[^\s<>"'\x60\[\](){} ,;!?]*)`)

func EmbeddedMedia(body string) ([]string, error) {
	ids := []string{}
	seen := map[string]bool{}
	for _, match := range managedToken.FindAllStringSubmatch(body, -1) {
		id := strings.TrimPrefix(match[2], "media://")
		if !uuidPattern.MatchString(id) {
			return nil, invalid([]apperror.FieldError{{Field: "body", Code: "format"}})
		}
		id = strings.ToLower(id)
		if !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	return ids, nil
}

func NormalizeMedia(refs []MediaReference) ([]MediaReference, error) {
	out := append([]MediaReference{}, refs...)
	pairs, positions := map[string]bool{}, map[string]bool{}
	featured := false
	for i := range out {
		r := &out[i]
		field := fmt.Sprintf("media.%d", i)
		code, key := "", ""
		switch {
		case !uuidPattern.MatchString(r.MediaID):
			key, code = "media_id", "uuid"
		case r.Role != "featured" && r.Role != "gallery" && r.Role != "attachment":
			key, code = "role", "oneof"
		case r.Position < 0:
			key, code = "position", "min"
		case int64(r.Position) > 2147483647:
			key, code = "position", "max"
		}
		if code != "" {
			return nil, invalid([]apperror.FieldError{{Field: field + "." + key, Code: code}})
		}
		r.MediaID = strings.ToLower(r.MediaID)
		pair, pos := r.Role+":"+r.MediaID, fmt.Sprintf("%s:%d", r.Role, r.Position)
		if pairs[pair] || positions[pos] || (r.Role == "featured" && featured) {
			return nil, invalid([]apperror.FieldError{{Field: field, Code: "unique"}})
		}
		pairs[pair], positions[pos] = true, true
		if r.Role == "featured" {
			featured = true
		}
	}
	rank := map[string]int{"featured": 0, "gallery": 1, "attachment": 2}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Role != b.Role {
			return rank[a.Role] < rank[b.Role]
		}
		if a.Position != b.Position {
			return a.Position < b.Position
		}
		return a.MediaID < b.MediaID
	})
	return out, nil
}

func (s *Service) GetMedia(ctx context.Context, id string) ([]MediaReference, error) {
	if !uuidPattern.MatchString(id) {
		return nil, invalid([]apperror.FieldError{{Field: "id", Code: "uuid"}})
	}
	repo, ok := s.repo.(MediaRepository)
	if !ok {
		return nil, translate("get content media", errors.New("media repository unavailable"))
	}
	refs, err := repo.GetMedia(ctx, strings.ToLower(id))
	if err != nil {
		return nil, translate("get content media", err)
	}
	return refs, nil
}
func (s *Service) ReplaceMedia(ctx context.Context, id string, refs []MediaReference) ([]MediaReference, error) {
	if !uuidPattern.MatchString(id) {
		return nil, invalid([]apperror.FieldError{{Field: "id", Code: "uuid"}})
	}
	refs, err := NormalizeMedia(refs)
	if err != nil {
		return nil, err
	}
	repo, ok := s.repo.(MediaRepository)
	if !ok {
		return nil, translate("replace content media", errors.New("media repository unavailable"))
	}
	refs, err = repo.ReplaceMedia(ctx, strings.ToLower(id), refs)
	if err != nil {
		return nil, translate("replace content media", err)
	}
	return refs, nil
}
