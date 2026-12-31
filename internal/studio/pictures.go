package studio

import (
	"context"
	"errors"
	"time"

	"kitandbard/internal/builder"
	"kitandbard/internal/streams"
)

// Why a picture for Pixel Lab could not be fetched.
var (
	ErrPictureUnavailable = errors.New("picture unavailable")
	ErrPictureNotImage    = errors.New("picture is not a PNG, JPEG, GIF or WebP")
	ErrPictureTooLarge    = errors.New("picture too large")
)

// PictureFetcher fetches a picture with the guarded client that checks streams.
type PictureFetcher interface {
	Picture(ctx context.Context, raw string) ([]byte, string, error)
}

// FetchPicture fetches a picture at a web address the parent gave, to make an icon from.
// Home-network addresses are allowed. The picture is handed back once and not kept.
func (s *Service) FetchPicture(ctx context.Context, raw string) ([]byte, string, error) {
	if s.opts.Pictures == nil {
		return nil, "", ErrNoStreamCheck
	}
	if !builder.ValidWebIconURL(raw) {
		return nil, "", ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	data, kind, err := s.opts.Pictures.Picture(ctx, raw)
	switch {
	case errors.Is(err, streams.ErrNotImage):
		return nil, "", ErrPictureNotImage
	case errors.Is(err, streams.ErrPictureTooLarge):
		return nil, "", ErrPictureTooLarge
	case err != nil:
		return nil, "", ErrPictureUnavailable
	}
	return data, kind, nil
}
