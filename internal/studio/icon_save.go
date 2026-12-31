package studio

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"kitandbard/internal/builder"
	"kitandbard/internal/icons"
	"kitandbard/internal/yoto"
)

// Saving Pixel Lab's icons.
var (
	ErrIconInvalid     = errors.New("icon is not a 16×16 PNG or GIF Pixel Lab can save")
	ErrIconNotFound    = errors.New("no such uploaded icon")
	ErrIconsUnwritable = errors.New("icon uploads unavailable")
)

const (
	IconRGBA = "rgba" // icons.Side×icons.Side non-premultiplied RGBA pixels
	IconGIF  = "gif"  // a GIF of that size, perhaps animated

	maxIconName  = 60               // characters
	recentUpload = 30 * time.Minute // a fresh upload stays offered while Yoto's list catches up
)

// IconUploader uploads an icon file with the Studio grant, as sent (autoConvert=false).
type IconUploader interface {
	UploadIcon(ctx context.Context, data []byte, contentType string) (yoto.UploadedIcon, error)
}

// NewIcon is what Pixel Lab saves.
type NewIcon struct {
	Format string // IconRGBA or IconGIF
	Data   []byte
	Name   string // optional local name
}

// SavedIcon is the icon in the account, uploaded now or found there already.
type SavedIcon struct {
	MediaID string
	Reused  bool
	Pixels  icons.Pixels
}

// SaveIcon puts a Pixel Lab icon in the account's uploads. An icon the account already has,
// as the same file or the same pixels, is reused without uploading: Yoto offers no way to
// remove an upload.
func (s *Service) SaveIcon(ctx context.Context, in NewIcon) (SavedIcon, error) {
	name, ok := iconName(in.Name)
	if !ok {
		return SavedIcon{}, ErrIconInvalid
	}
	file, contentType, p, err := iconFile(in)
	if err != nil {
		return SavedIcon{}, err
	}
	saved := SavedIcon{Pixels: p}
	if saved.MediaID, err = s.uploadedAlready(ctx, file, p); err != nil {
		return SavedIcon{}, err
	}
	saved.Reused = saved.MediaID != ""
	if !saved.Reused {
		if s.opts.Uploader == nil {
			return SavedIcon{}, ErrIconsUnwritable
		}
		up, err := s.opts.Uploader.UploadIcon(ctx, file, contentType)
		if err != nil {
			return SavedIcon{}, err
		}
		if !builder.ValidIconRef("yoto:#" + up.MediaID) {
			return SavedIcon{}, errors.New("studio: Yoto answered an icon upload with an unusable media ID")
		}
		saved.MediaID = up.MediaID
	}
	if err := s.keepSavedIcon(ctx, saved, name); err != nil {
		return SavedIcon{}, err
	}
	return saved, nil
}

// iconFile is the file to upload: the server writes still pixels as a PNG with alpha.
func iconFile(in NewIcon) (file []byte, contentType string, p icons.Pixels, err error) {
	switch {
	case in.Format == IconRGBA:
		file, err = icons.EncodePNG(in.Data, icons.Side)
		contentType = "image/png"
	case in.Format == IconGIF && len(in.Data) <= icons.MaxGIFBytes && bytes.HasPrefix(in.Data, []byte("GIF8")):
		file, contentType = in.Data, "image/gif"
	default:
		return nil, "", icons.Pixels{}, ErrIconInvalid
	}
	if err != nil {
		return nil, "", icons.Pixels{}, ErrIconInvalid
	}
	p, err = icons.Fingerprint(file)
	if err != nil || p.Width != icons.Side || p.Height != icons.Side {
		return nil, "", icons.Pixels{}, ErrIconInvalid
	}
	return file, contentType, p, nil
}

// uploadedAlready is the media ID of an upload with this file or these pixels, or "".
func (s *Service) uploadedAlready(ctx context.Context, file []byte, p icons.Pixels) (string, error) {
	catalog, err := s.opts.Store.IconCatalog(ctx)
	if err != nil {
		return "", err
	}
	stored, err := s.opts.Store.IconPixels(ctx)
	if err != nil {
		return "", err
	}
	id, same := icons.MediaID(file), ""
	for _, c := range catalog {
		if c.Source != CatalogUploads {
			continue
		}
		if c.MediaID == id {
			return id, nil
		}
		if same == "" && stored[c.MediaID].Hash == p.Hash {
			same = c.MediaID
		}
	}
	return same, nil
}

// keepSavedIcon offers the icon in the picker at once, with its pixels and name.
func (s *Service) keepSavedIcon(ctx context.Context, saved SavedIcon, name string) error {
	now := s.opts.Now()
	if !saved.Reused {
		s.mu.Lock()
		s.savedIcons[saved.MediaID] = now
		s.mu.Unlock()
	}
	if err := s.opts.Store.AddIconCatalog(ctx, CatalogIcon{Source: CatalogUploads, MediaID: saved.MediaID, CreatedAt: now}); err != nil {
		return err
	}
	if err := s.opts.Store.SaveIconPixels(ctx, now, saved.MediaID, saved.Pixels); err != nil {
		return err
	}
	if name == "" {
		return nil
	}
	return s.opts.Store.SaveIconName(ctx, now, saved.MediaID, name)
}

// NameIcon sets or, with "", removes the local name of one of the account's uploads.
func (s *Service) NameIcon(ctx context.Context, mediaID, name string) error {
	name, ok := iconName(name)
	if !ok {
		return ErrIconInvalid
	}
	catalog, err := s.opts.Store.IconCatalog(ctx)
	if err != nil {
		return err
	}
	for _, c := range catalog {
		if c.Source == CatalogUploads && c.MediaID == mediaID {
			return s.opts.Store.SaveIconName(ctx, s.opts.Now(), mediaID, name)
		}
	}
	return ErrIconNotFound
}

// iconName tidies spaces; it refuses control characters and names over maxIconName.
func iconName(raw string) (string, bool) {
	name := strings.Join(strings.Fields(raw), " ")
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) > maxIconName ||
		strings.ContainsFunc(name, unicode.IsControl) {
		return "", false
	}
	return name, true
}

// withRecentUploads adds icons uploaded here in the last half hour that a read of Yoto's list
// missed, so a read already running when one was saved does not hide it again.
func (s *Service) withRecentUploads(list []CatalogIcon) []CatalogIcon {
	listed := make(map[string]bool, len(list))
	for _, c := range list {
		listed[c.MediaID] = true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.opts.Now()
	for id, at := range s.savedIcons {
		switch {
		case now.Sub(at) > recentUpload:
			delete(s.savedIcons, id)
		case !listed[id]:
			list = append(list, CatalogIcon{Source: CatalogUploads, MediaID: id, CreatedAt: at})
		}
	}
	return list
}
