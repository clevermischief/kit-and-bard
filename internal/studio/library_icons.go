package studio

import (
	"context"
	"time"

	"kitandbard/internal/icons"
	"kitandbard/internal/yoto"
)

// LibraryIconUse is one chapter or track of a card in the household's library (official
// cards included) that shows an icon.
type LibraryIconUse struct {
	CardID    string
	CardTitle string
	Title     string
	IconURL   string    // the icon's image on Yoto, as the card detail holds it
	AddedAt   time.Time // when the card joined the library; zero when unknown
}

// LibraryIcons reads the icons on every card in the shared library (shared metadata
// interface, never listening state). Nil leaves the list to Studio's own sources.
type LibraryIcons interface {
	LibraryIconUses(ctx context.Context) ([]LibraryIconUse, error)
}

// libraryIcons turns the library's uses into icons. Only Yoto's icon images can be put on
// a chapter, so an image elsewhere is left out. Cards Studio indexes itself (own, so
// counted already) are skipped.
func (s *Service) libraryIcons(ctx context.Context, own map[string]bool) ([]icons.Icon, error) {
	if s.opts.Library == nil {
		return nil, nil
	}
	uses, err := s.opts.Library.LibraryIconUses(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]icons.Icon, 0, len(uses))
	for _, u := range uses {
		ref := yoto.IconRefFromImageURL(u.IconURL)
		if ref == "" || own[u.CardID] {
			continue
		}
		out = append(out, icons.Icon{Ref: ref, Sources: icons.FromLibrary, AddedAt: u.AddedAt,
			Uses: []icons.Use{{CardID: u.CardID, CardTitle: u.CardTitle, Title: u.Title}}})
	}
	return out, nil
}
