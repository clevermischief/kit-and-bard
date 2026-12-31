package studio

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"time"

	"kitandbard/internal/builder"
	"kitandbard/internal/yoto"
)

// Covers made in Studio are kept on this server, with how they were made, and go to Yoto
// only when a card is made or updated.

const (
	MaxCoverImageBytes   = 2 << 20        // a finished cover, 640 × 1014 from the browser
	MaxCoverPictureBytes = 4 << 20        // a picture in a design; the browser shrinks a larger one
	coverGrace           = 24 * time.Hour // how long a cover no draft holds stays, for a draft not yet saved
)

// CoverFile is a picture's bytes and what they are.
type CoverFile struct {
	ContentType string
	Data        []byte
}

// Cover is one kept cover. SentTo is its address on Yoto, "" until a card was made with it.
type Cover struct {
	ID     int64
	Design CoverDesign
	Image  CoverFile
	SentTo string
}

// CoverStore keeps covers and the pictures they are made from; ErrNotFound for a missing one.
type CoverStore interface {
	CoverReader
	SaveCover(ctx context.Context, now time.Time, c Cover) (int64, error) // ErrCoverInvalid if a picture is missing
	SetCoverSent(ctx context.Context, id int64, url string) error
	SaveCoverPicture(ctx context.Context, now time.Time, sha256 string, f CoverFile) error
	PruneCovers(ctx context.Context, before time.Time) error
}

type CoverReader interface {
	Cover(ctx context.Context, id int64) (Cover, error)
	CoverSentTo(ctx context.Context, url string) (int64, error)
	CoverPicture(ctx context.Context, sha256 string) (CoverFile, error)
	CoverSeries(ctx context.Context, limit int) ([]CoverSeries, error) // last used first
}

var pictureDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)

// SaveCoverPicture keeps a picture for a design and answers its SHA-256.
func (s *Service) SaveCoverPicture(ctx context.Context, data []byte) (string, error) {
	kind := http.DetectContentType(data)
	if len(data) == 0 || len(data) > MaxCoverPictureBytes || (kind != "image/png" && kind != "image/jpeg" && kind != "image/webp") {
		return "", ErrCoverInvalid
	}
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	return digest, s.opts.Store.SaveCoverPicture(ctx, s.opts.Now(), digest, CoverFile{ContentType: kind, Data: data})
}

// CoverPicture reads a design's picture back.
func (s *Service) CoverPicture(ctx context.Context, digest string) (CoverFile, error) {
	if !pictureDigest.MatchString(digest) {
		return CoverFile{}, ErrNotFound
	}
	return s.opts.Store.CoverPicture(ctx, digest)
}

// SaveCover keeps a finished cover and its design, and answers it for the draft. Nothing goes
// to Yoto. Covers tried and left behind are cleared on the way.
func (s *Service) SaveCover(ctx context.Context, design CoverDesign, image []byte) (Cover, error) {
	kind := http.DetectContentType(image)
	if len(image) == 0 || len(image) > MaxCoverImageBytes || (kind != "image/png" && kind != "image/jpeg") || !validDesign(design) {
		return Cover{}, ErrCoverInvalid
	}
	now := s.opts.Now()
	c := Cover{Design: design, Image: CoverFile{ContentType: kind, Data: image}}
	var err error
	if c.ID, err = s.opts.Store.SaveCover(ctx, now, c); err != nil {
		return Cover{}, err
	}
	if err := s.opts.Store.PruneCovers(ctx, now.Add(-coverGrace)); err != nil {
		s.opts.Logger.WarnContext(ctx, "studio: clear unused covers", "err", err)
	}
	return c, nil
}

// CoverSeries lists the series looks covers were made with, last used first.
func (s *Service) CoverSeries(ctx context.Context) ([]CoverSeries, error) {
	return s.opts.Store.CoverSeries(ctx, maxSeriesLooks)
}

// Cover loads one kept cover.
func (s *Service) Cover(ctx context.Context, id int64) (Cover, error) {
	return s.opts.Store.Cover(ctx, id)
}

// sentCover is a draft's cover choice as a card can carry it: a cover kept here is uploaded to
// Yoto, once, and becomes its address there. Any other choice is answered as it is.
func (s *Service) sentCover(ctx context.Context, chosen string) (string, error) {
	id, kept := builder.KeptCoverID(chosen)
	if !kept {
		return chosen, nil
	}
	c, err := s.opts.Store.Cover(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return "", builder.Problems{{Code: builder.CodeCoverUnknown}}
	}
	if err != nil || c.SentTo != "" {
		return c.SentTo, err
	}
	url, err := s.uploadCover(ctx, c.Image.Data)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
	defer cancel()
	return url, s.opts.Store.SetCoverSent(ctx, id, url)
}

// madeCover is the kept cover a card on Yoto was made with, as a draft names it, or "".
func (s *Service) madeCover(ctx context.Context, url string) (string, error) {
	if yoto.UploadedCoverURL(url) == "" {
		return "", nil
	}
	id, err := s.opts.Store.CoverSentTo(ctx, url)
	if errors.Is(err, ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return builder.KeptCover(id), nil
}
