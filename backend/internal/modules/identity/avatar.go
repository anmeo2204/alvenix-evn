package identity

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/jpeg" // registers the decoders image.DecodeConfig needs
	_ "image/png"
	"net/http"

	"golang-core/backend/internal/shared/apperror"
	_ "golang.org/x/image/webp"
)

const (
	MaxAvatarBytes = 1 << 20
	maxAvatarSide  = 4096
)

// Avatar is a user's profile picture. Version changes with every upload (cache busting); 0 means none.
type Avatar struct {
	MIME    string
	Data    []byte
	Version int64
}

// SetAvatar stores the caller's avatar after checking the bytes really are a small jpeg, png or webp.
func (s *Service) SetAvatar(ctx context.Context, p Principal, data []byte) error {
	mime := http.DetectContentType(data)
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	ok := err == nil && len(data) > 0 && len(data) <= MaxAvatarBytes &&
		cfg.Width > 0 && cfg.Height > 0 && cfg.Width <= maxAvatarSide && cfg.Height <= maxAvatarSide &&
		(mime == "image/jpeg" && format == "jpeg" || mime == "image/png" && format == "png" || mime == "image/webp" && format == "webp")
	if !ok {
		return apperror.New(apperror.Validation, "Avatar must be a jpeg, png or webp image up to 1 MB and 4096x4096 pixels", nil)
	}
	if err := s.repo.SetAvatar(ctx, p.User.ID, mime, data); err != nil {
		if errors.Is(err, ErrNotFound) {
			return unauthorized()
		}
		return internal(err)
	}
	return nil
}

func (s *Service) DeleteAvatar(ctx context.Context, p Principal) error {
	if err := s.repo.DeleteAvatar(ctx, p.User.ID); err != nil {
		return internal(err)
	}
	return nil
}

func (s *Service) Avatar(ctx context.Context, userID string) (Avatar, error) {
	a, err := s.repo.Avatar(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		return Avatar{}, apperror.New(apperror.NotFound, "", nil)
	}
	if err != nil {
		return Avatar{}, internal(err)
	}
	return a, nil
}
