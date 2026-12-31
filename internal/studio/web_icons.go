package studio

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"time"

	"kitandbard/internal/builder"
	"kitandbard/internal/icons"
	"kitandbard/internal/streams"
)

// WebIconFetcher fetches a web icon with the guarded client that checks streams.
type WebIconFetcher interface {
	FreshIcon(ctx context.Context, owner, raw string, fresh bool) ([]byte, string, error)
}

// Web icon check results.
const (
	WebIconOK          = "ok"
	WebIconUnavailable = "unavailable" // no answer, an error, or too large
	WebIconNotImage    = "not_image"   // an answer that is not a raster image

	WarnNotPNGOrGIF = "not_png_or_gif"
	WarnNot16x16    = "not_16x16" // newer players may show larger icons
)

// maxWebIconPreview bounds the image handed back for the parent's preview; real icons are
// a few hundred bytes.
const maxWebIconPreview = 64 << 10

// WebIconCheck is what the server found at a web icon's address. Size and Frames are
// 0 when the image's size could not be read. Kit & Bard never hosts a web icon: Preview is
// shown to the parent once and not kept.
type WebIconCheck struct {
	Status      string
	Format      string // the image's media type, e.g. "image/png"
	Width       int
	Height      int
	Frames      int
	Preview     []byte // nil unless Status is ok and the image is small
	HomeNetwork bool   // the address is on the home network: players outside it cannot fetch it
	Warnings    []string
	CheckedAt   time.Time
}

// CheckWebIcon fetches a web icon's address as a player would and says what is there. It
// warns, without refusing, when the image is not a 16×16 PNG or GIF.
func (s *Service) CheckWebIcon(ctx context.Context, raw string, fresh bool) (WebIconCheck, error) {
	if s.opts.WebIcons == nil {
		return WebIconCheck{}, ErrNoStreamCheck
	}
	if !builder.ValidWebIconURL(raw) {
		return WebIconCheck{}, ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	data, kind, err := s.opts.WebIcons.FreshIcon(ctx, "studio", raw, fresh)
	check := WebIconCheck{Status: WebIconOK, Format: kind, HomeNetwork: streams.HomeNetwork(hostOf(raw)), Warnings: []string{}, CheckedAt: s.opts.Now()}
	switch {
	case errors.Is(err, streams.ErrNotImage):
		check.Status = WebIconNotImage
		return check, nil
	case err != nil:
		check.Status = WebIconUnavailable
		return check, nil
	}
	check.Width, check.Height, check.Frames = webIconSize(data, kind)
	if kind != "image/png" && kind != "image/gif" {
		check.Warnings = append(check.Warnings, WarnNotPNGOrGIF)
	}
	if check.Width != 0 && (check.Width != 16 || check.Height != 16) {
		check.Warnings = append(check.Warnings, WarnNot16x16)
	}
	if len(data) <= maxWebIconPreview {
		check.Preview = data
	}
	return check, nil
}

// webIconSize reads an image's size, and a PNG or GIF's frame count, without decoding a
// large image's pixels.
func webIconSize(data []byte, kind string) (width, height, frames int) {
	if p, err := icons.Fingerprint(data); err == nil {
		return p.Width, p.Height, p.Frames
	}
	var config image.Config
	var err error
	switch kind {
	case "image/png":
		config, err = png.DecodeConfig(bytes.NewReader(data))
	case "image/gif":
		config, err = gif.DecodeConfig(bytes.NewReader(data))
	case "image/jpeg":
		config, err = jpeg.DecodeConfig(bytes.NewReader(data))
	default:
		return 0, 0, 0
	}
	if err != nil {
		return 0, 0, 0
	}
	return config.Width, config.Height, 1
}
