package storage

import (
	"context"
	"time"

	"kitandbard/internal/icons"
	"kitandbard/internal/storage/studiodb"
	"kitandbard/internal/studio"
)

// ReplaceIconCatalog swaps one source's icons for a fresh read and records when it was
// read.
func (s *Store) ReplaceIconCatalog(ctx context.Context, now time.Time, source string, list []studio.CatalogIcon) error {
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := studiodb.New(tx)
	if err := q.DeleteIconCatalog(ctx, source); err != nil {
		return err
	}
	for _, icon := range list {
		created := int64(0)
		if !icon.CreatedAt.IsZero() {
			created = max(icon.CreatedAt.UnixMilli(), 0)
		}
		if err := q.InsertIconCatalog(ctx, studiodb.InsertIconCatalogParams{Source: source, MediaID: icon.MediaID,
			Title: icon.Title, CreatedAt: created}); err != nil {
			return err
		}
	}
	if err := q.SaveIconCatalogRead(ctx, studiodb.SaveIconCatalogReadParams{Source: source, ReadAt: now.UnixMilli()}); err != nil {
		return err
	}
	return tx.Commit()
}

// IconCatalog lists every catalogue icon, by source and media ID.
func (s *Store) IconCatalog(ctx context.Context) ([]studio.CatalogIcon, error) {
	rows, err := studiodb.New(s.tenant.read).ListIconCatalog(ctx)
	if err != nil {
		return nil, err
	}
	list := make([]studio.CatalogIcon, 0, len(rows))
	for _, row := range rows {
		icon := studio.CatalogIcon{Source: row.Source, MediaID: row.MediaID, Title: row.Title}
		if row.CreatedAt > 0 {
			icon.CreatedAt = time.UnixMilli(row.CreatedAt)
		}
		list = append(list, icon)
	}
	return list, nil
}

// IconCatalogReads says when each catalogue source was last read.
func (s *Store) IconCatalogReads(ctx context.Context) (map[string]time.Time, error) {
	rows, err := studiodb.New(s.tenant.read).ListIconCatalogReads(ctx)
	if err != nil {
		return nil, err
	}
	reads := make(map[string]time.Time, len(rows))
	for _, row := range rows {
		reads[row.Source] = time.UnixMilli(row.ReadAt)
	}
	return reads, nil
}

// SaveIconPixels keeps what one icon's image looks like.
func (s *Store) SaveIconPixels(ctx context.Context, now time.Time, mediaID string, p icons.Pixels) error {
	return studiodb.New(s.tenant.write).SaveIconPixels(ctx, studiodb.SaveIconPixelsParams{MediaID: mediaID, Hash: p.Hash,
		Width: int64(p.Width), Height: int64(p.Height), Frames: int64(p.Frames), FirstFrame: append([]byte{}, p.First...),
		ReadAt: now.UnixMilli()})
}

// IconPixels is every icon image read so far, by media ID.
func (s *Store) IconPixels(ctx context.Context) (map[string]icons.Pixels, error) {
	rows, err := studiodb.New(s.tenant.read).ListIconPixels(ctx)
	if err != nil {
		return nil, err
	}
	prints := make(map[string]icons.Pixels, len(rows))
	for _, row := range rows {
		prints[row.MediaID] = icons.Pixels{Hash: row.Hash, Width: int(row.Width), Height: int(row.Height),
			Frames: int(row.Frames), First: row.FirstFrame}
	}
	return prints, nil
}

// IconPixelIDs names the icons whose image has been read.
func (s *Store) IconPixelIDs(ctx context.Context) (map[string]bool, error) {
	ids, err := studiodb.New(s.tenant.read).ListIconPixelIDs(ctx)
	if err != nil {
		return nil, err
	}
	known := make(map[string]bool, len(ids))
	for _, id := range ids {
		known[id] = true
	}
	return known, nil
}

// AddIconCatalog keeps one icon in a source until the next read replaces the source: an
// icon uploaded from Pixel Lab is offered at once.
func (s *Store) AddIconCatalog(ctx context.Context, icon studio.CatalogIcon) error {
	return studiodb.New(s.tenant.write).InsertIconCatalog(ctx, studiodb.InsertIconCatalogParams{Source: icon.Source,
		MediaID: icon.MediaID, Title: icon.Title, CreatedAt: max(icon.CreatedAt.UnixMilli(), 0)})
}

// SaveIconName keeps a parent's name for an uploaded icon; an empty name removes it.
func (s *Store) SaveIconName(ctx context.Context, now time.Time, mediaID, name string) error {
	q := studiodb.New(s.tenant.write)
	if name == "" {
		return q.DeleteIconName(ctx, mediaID)
	}
	return q.SaveIconName(ctx, studiodb.SaveIconNameParams{MediaID: mediaID, Name: name, UpdatedAt: now.UnixMilli()})
}

// IconNames is every local icon name, by media ID.
func (s *Store) IconNames(ctx context.Context) (map[string]string, error) {
	rows, err := studiodb.New(s.tenant.read).ListIconNames(ctx)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(rows))
	for _, row := range rows {
		names[row.MediaID] = row.Name
	}
	return names, nil
}
