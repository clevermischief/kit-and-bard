package storage

import (
	"context"
	"time"

	"kitandbard/internal/storage/librarydb"
	"kitandbard/internal/studio"
)

// LibraryIconUses lists every chapter and track icon on the library's current cards for
// Studio's icon list: card contents only, never listening.
func (s *Store) LibraryIconUses(ctx context.Context) ([]studio.LibraryIconUse, error) {
	rows, err := librarydb.New(s.tenant.read).LibraryIconUses(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]studio.LibraryIconUse, 0, len(rows))
	for _, r := range rows {
		use := studio.LibraryIconUse{CardID: r.CardID, CardTitle: r.CardTitle, Title: r.Title, IconURL: r.IconUrl}
		if r.AddedAt > 0 {
			use.AddedAt = time.UnixMilli(r.AddedAt)
		}
		out = append(out, use)
	}
	return out, nil
}
