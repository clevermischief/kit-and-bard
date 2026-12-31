package streams

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"
)

// Why a web-address icon or picture could not be had.
var (
	ErrIconUnavailable = errors.New("icon unavailable")
	ErrNotImage        = errors.New("icon is not an image")
	ErrPictureTooLarge = errors.New("picture too large")
)

// MaxIconBytes bounds a 16x16 icon download; real icons are a few hundred bytes.
const MaxIconBytes = 256 << 10

// MaxPictureBytes bounds a picture Pixel Lab makes an icon from.
const MaxPictureBytes = 10 << 20

// FetchIcon downloads a web-address icon. Only raster images are accepted, so
// nothing scriptable (SVG, HTML) is ever served from the dashboard's origin.
func FetchIcon(ctx context.Context, client *http.Client, raw string) ([]byte, string, error) {
	data, kind, err := fetchImage(ctx, client, raw, MaxIconBytes, 10*time.Second)
	if errors.Is(err, ErrPictureTooLarge) {
		err = ErrIconUnavailable
	}
	return data, kind, err
}

// FetchPicture downloads a picture to make an icon from: a PNG, JPEG, GIF or WebP of at
// most MaxPictureBytes.
func FetchPicture(ctx context.Context, client *http.Client, raw string) ([]byte, string, error) {
	data, kind, err := fetchImage(ctx, client, raw, MaxPictureBytes, 30*time.Second)
	if err == nil && kind == "image/bmp" {
		return nil, "", ErrNotImage
	}
	return data, kind, err
}

func fetchImage(ctx context.Context, client *http.Client, raw string, limit int64, timeout time.Duration) ([]byte, string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	response, _, err := fetch(ctx, client, http.MethodGet, raw)
	if err != nil {
		return nil, "", ErrIconUnavailable
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return nil, "", ErrIconUnavailable
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	switch {
	case err != nil || len(data) == 0:
		return nil, "", ErrIconUnavailable
	case int64(len(data)) > limit:
		return nil, "", ErrPictureTooLarge
	}
	switch kind := http.DetectContentType(data); kind {
	case "image/png", "image/gif", "image/jpeg", "image/webp", "image/bmp":
		return data, kind, nil
	default:
		return nil, "", ErrNotImage
	}
}
