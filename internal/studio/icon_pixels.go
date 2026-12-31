package studio

import (
	"context"
	"strings"
	"time"

	"kitandbard/internal/icons"
)

const iconImageRetry = 24 * time.Hour // after an image could not be fetched

// IconImages reads an icon's image through the artwork cache, which also warms it
// for the picker. KeepIcon marks an icon's image so the cache never removes it (icons are
// retained permanently); it costs no I/O once marked.
type IconImages interface {
	IconImage(ctx context.Context, ref string) ([]byte, error)
	KeepIcon(ctx context.Context, ref string) error
}

// IconPixelStore keeps what each icon's image looks like, by media ID.
type IconPixelStore interface {
	SaveIconPixels(ctx context.Context, now time.Time, mediaID string, p icons.Pixels) error
	IconPixels(ctx context.Context) (map[string]icons.Pixels, error)
	IconPixelIDs(ctx context.Context) (map[string]bool, error)
}

// IconList is the picker's catalogue, with when each source was last read and how many
// icons' images have been read so far.
type IconList struct {
	Icons []icons.Icon
	Reads map[string]time.Time // CatalogYoto and CatalogUploads
	Read  int                  // icons whose image has been read
	Total int                  // icons before identical ones are folded together
}

// readIconPixels marks every icon's image to be kept, then reads the images of every icon
// not read before, so one index finishes the
// folding and grouping; the catalogue it reads is bounded per source. A media ID names one
// image for good, so each is read once; one whose image is not an icon is kept without
// pixels and never read again. A failed fetch is tried again a day later.
func (s *Service) readIconPixels(ctx context.Context) error {
	if s.opts.Images == nil {
		return nil
	}
	list, err := s.iconList(ctx)
	if err != nil {
		return err
	}
	known, err := s.opts.Store.IconPixelIDs(ctx)
	if err != nil {
		return err
	}
	if err := s.keepIconImages(ctx, list); err != nil {
		return err
	}
	failed := 0
	for _, ref := range s.dueIconImages(list, known) {
		if ctx.Err() != nil {
			break
		}
		data, err := s.opts.Images.IconImage(ctx, ref)
		if err != nil {
			s.iconImageFailed(strings.TrimPrefix(ref, "yoto:#"))
			failed++
			continue
		}
		p, err := icons.Fingerprint(data)
		if err != nil {
			p = icons.Pixels{} // read, but not an icon: kept so it is not read again
		}
		if err := s.opts.Store.SaveIconPixels(ctx, s.opts.Now(), strings.TrimPrefix(ref, "yoto:#"), p); err != nil {
			return err
		}
	}
	if failed > 0 && ctx.Err() == nil {
		s.opts.Logger.WarnContext(ctx, "studio: icon images not read", "count", failed)
	}
	return ctx.Err()
}

// dueIconImages is the references whose image is not read yet.
func (s *Service) dueIconImages(list []icons.Icon, known map[string]bool) []string {
	var due []string
	for _, icon := range list {
		if id := strings.TrimPrefix(icon.Ref, "yoto:#"); !known[id] && s.iconImageDue(id) {
			due = append(due, icon.Ref)
		}
	}
	return due
}

func (s *Service) iconImageDue(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	failed, ok := s.iconFailed[id]
	if ok && s.opts.Now().Sub(failed) >= iconImageRetry {
		delete(s.iconFailed, id)
		return true
	}
	return !ok
}

func (s *Service) iconImageFailed(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.iconFailed[id] = s.opts.Now()
}

// keepIconImages marks every icon's image to be kept for good. One that cannot be
// marked is read and shown as before, only not kept.
func (s *Service) keepIconImages(ctx context.Context, list []icons.Icon) error {
	for _, icon := range list {
		if err := s.opts.Images.KeepIcon(ctx, icon.Ref); err != nil && ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return nil
}
