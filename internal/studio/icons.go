package studio

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"kitandbard/internal/builder"
	"kitandbard/internal/icons"
	"kitandbard/internal/yoto"
)

// Icon catalogue sources in the Studio store.
const (
	CatalogYoto    = "yoto"    // Yoto's named public icons
	CatalogUploads = "uploads" // the icons this account uploaded
)

const (
	yotoIconsEvery  = 24 * time.Hour // Yoto's named icons rarely change
	maxCatalogIcons = 5000           // per source
	maxIconTitle    = 200            // characters
)

// CatalogIcon is one icon as last read from Yoto.
type CatalogIcon struct {
	Source    string
	MediaID   string
	Title     string // "" for an upload
	CreatedAt time.Time
}

// IconStore keeps the icon catalogue read with the Studio grant.
type IconStore interface {
	ReplaceIconCatalog(ctx context.Context, now time.Time, source string, list []CatalogIcon) error
	IconCatalog(ctx context.Context) ([]CatalogIcon, error)
	IconCatalogReads(ctx context.Context) (map[string]time.Time, error)
	IconPixelStore
	SavedIconStore
}

// SavedIconStore keeps Pixel Lab's uploads offered at once, and their local names.
type SavedIconStore interface {
	AddIconCatalog(ctx context.Context, icon CatalogIcon) error
	SaveIconName(ctx context.Context, now time.Time, mediaID, name string) error
	IconNames(ctx context.Context) (map[string]string, error)
}

// IconReader lists Yoto's named icons and this account's uploads with the Studio grant
// (user:icons:manage).
type IconReader interface {
	PublicIcons(ctx context.Context) ([]yoto.PublicIcon, error)
	UserIcons(ctx context.Context) ([]yoto.UserIcon, error)
}

// Icons lists every static icon the picker offers: those on the household's own cards,
// Yoto's named icons and this account's uploads. Icons with identical pixels are one
// entry and near-identical ones share a variant group. Asking also starts a read of
// the cards and the catalogue when the last one is old.
func (s *Service) Icons(ctx context.Context) (IconList, error) {
	s.RefreshIndex(false)
	list, err := s.iconList(ctx)
	if err != nil {
		return IconList{}, err
	}
	stored, err := s.opts.Store.IconPixels(ctx)
	if err != nil {
		return IconList{}, err
	}
	reads, err := s.opts.Store.IconCatalogReads(ctx)
	if err != nil {
		return IconList{}, err
	}
	prints := make(map[string]icons.Pixels, len(stored))
	read := 0
	for _, icon := range list {
		if p, ok := stored[strings.TrimPrefix(icon.Ref, "yoto:#")]; ok {
			prints[icon.Ref] = p
			read++
		}
	}
	return IconList{Icons: icons.Arrange(list, prints), Reads: reads, Read: read, Total: len(list)}, nil
}

// iconList is every static icon, one entry per reference.
func (s *Service) iconList(ctx context.Context) ([]icons.Icon, error) {
	cards, err := s.opts.Store.CardVersions(ctx)
	if err != nil {
		return nil, err
	}
	catalog, err := s.opts.Store.IconCatalog(ctx)
	if err != nil {
		return nil, err
	}
	names, err := s.opts.Store.IconNames(ctx)
	if err != nil {
		return nil, err
	}
	named, uploads := make([]icons.Icon, 0, len(catalog)), []icons.Icon{}
	for _, c := range catalog {
		ref := "yoto:#" + c.MediaID
		if c.Source == CatalogUploads {
			uploads = append(uploads, icons.Icon{Ref: ref, Title: names[c.MediaID], Sources: icons.FromUploads, AddedAt: c.CreatedAt})
			continue
		}
		named = append(named, icons.Icon{Ref: ref, Title: c.Title, Sources: icons.FromYoto})
	}
	own := make(map[string]bool, len(cards))
	for id := range cards {
		own[id] = true
	}
	library, err := s.libraryIcons(ctx, own)
	if err != nil {
		return nil, err
	}
	placements, err := s.opts.Store.OwnIconPlacements(ctx)
	if err != nil {
		return nil, err
	}
	return icons.Merge(placements, uploads, library, named), nil
}

// readIconCatalog reads this account's uploads on every index, and Yoto's named icons
// once a day. Without a reader the catalogue stays empty and the picker offers the
// household's card icons only.
func (s *Service) readIconCatalog(ctx context.Context) error {
	if s.opts.Icons == nil {
		return nil
	}
	reads, err := s.opts.Store.IconCatalogReads(ctx)
	if err != nil {
		return err
	}
	if s.opts.Now().Sub(reads[CatalogYoto]) > yotoIconsEvery {
		public, err := s.opts.Icons.PublicIcons(ctx)
		if err != nil {
			return err
		}
		list := make([]CatalogIcon, 0, len(public))
		for _, p := range public {
			list = append(list, CatalogIcon{Source: CatalogYoto, MediaID: p.MediaID, Title: p.Title})
		}
		if err := s.saveCatalog(ctx, CatalogYoto, list); err != nil {
			return err
		}
	}
	uploaded, err := s.opts.Icons.UserIcons(ctx)
	if err != nil {
		return err
	}
	list := make([]CatalogIcon, 0, len(uploaded))
	for _, u := range uploaded {
		created, _ := time.Parse(time.RFC3339Nano, u.CreatedAt) // zero when Yoto gave none
		list = append(list, CatalogIcon{Source: CatalogUploads, MediaID: u.MediaID, CreatedAt: created})
	}
	return s.saveCatalog(ctx, CatalogUploads, s.withRecentUploads(list))
}

// saveCatalog keeps the valid entries of one source, bounded, replacing what was there.
func (s *Service) saveCatalog(ctx context.Context, source string, list []CatalogIcon) error {
	kept := make([]CatalogIcon, 0, min(len(list), maxCatalogIcons))
	for _, c := range list {
		if len(kept) == maxCatalogIcons {
			break
		}
		if !builder.ValidIconRef("yoto:#"+c.MediaID) || !utf8.ValidString(c.Title) {
			continue
		}
		c.Title = strings.TrimSpace(c.Title)
		if utf8.RuneCountInString(c.Title) > maxIconTitle {
			c.Title = string([]rune(c.Title)[:maxIconTitle])
		}
		kept = append(kept, c)
	}
	return s.opts.Store.ReplaceIconCatalog(ctx, s.opts.Now(), source, kept)
}

// indexIcons reads the catalogue after the cards, then the images of new icons; a failure
// is logged like the index's.
func (s *Service) indexIcons(ctx context.Context) {
	err := s.readIconCatalog(ctx)
	switch {
	case errors.Is(err, yoto.ErrSignInRequired):
		s.opts.Logger.DebugContext(ctx, "studio: icons not read; Studio is not signed in")
	case err != nil && ctx.Err() == nil:
		s.opts.Logger.WarnContext(ctx, "studio: read icons", "err", err)
	}
	if err := s.readIconPixels(ctx); err != nil && ctx.Err() == nil {
		s.opts.Logger.WarnContext(ctx, "studio: read icon images", "err", err)
	}
}
