package studio

import (
	"context"
	"errors"
	"time"

	"kitandbard/internal/icons"
)

// Converting moving GIFs for Pixel Lab.
var (
	ErrIconTooLarge = errors.New("moving icon over the size limit")
	ErrConvertBusy  = errors.New("too many conversions in progress")
)

const (
	convertSlots   = 2                // conversions at once: they need memory and a core each
	convertTimeout = 20 * time.Second // longest conversion
)

// ConvertedIcon is a moving icon made from a GIF, not yet saved anywhere.
type ConvertedIcon struct {
	GIF      []byte
	Frames   int
	Duration time.Duration
}

// ConvertIcon makes a 16×16 moving icon from a GIF the parent gave: the window or fit, then
// the frames chosen. Nothing is kept. At most two run at once; another waits a little, then
// is told to try again.
func (s *Service) ConvertIcon(ctx context.Context, data []byte, fit icons.Fit, frames icons.Frames) (ConvertedIcon, error) {
	wait, cancel := context.WithTimeout(ctx, s.opts.Queue)
	defer cancel()
	select {
	case s.converting <- struct{}{}:
		defer func() { <-s.converting }()
	case <-wait.Done():
		if ctx.Err() != nil {
			return ConvertedIcon{}, ctx.Err()
		}
		return ConvertedIcon{}, ErrConvertBusy
	}
	ctx, stop := context.WithTimeout(ctx, convertTimeout)
	defer stop()
	out, err := icons.ConvertGIF(ctx, data, fit, frames, icons.Side)
	switch {
	case errors.Is(err, icons.ErrGIFTooLarge), errors.Is(err, context.DeadlineExceeded):
		return ConvertedIcon{}, ErrPictureTooLarge
	case errors.Is(err, icons.ErrIconTooLarge):
		return ConvertedIcon{}, ErrIconTooLarge
	case err != nil:
		return ConvertedIcon{}, ErrIconInvalid
	}
	info, err := icons.ScanGIF(out)
	if err != nil {
		return ConvertedIcon{}, err
	}
	total := 0
	for _, d := range info.Delays {
		total += d
	}
	return ConvertedIcon{GIF: out, Frames: len(info.Delays), Duration: time.Duration(total) * 10 * time.Millisecond}, nil
}
