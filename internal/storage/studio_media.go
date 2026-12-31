package storage

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"kitandbard/internal/media"
	"kitandbard/internal/storage/studiodb"
)

// Studio files in the Studio store: the list of kept files and the parent's settings.

func mediaItem(r studiodb.StudioMedium) media.Item {
	return media.Item{ID: r.ID, Kind: r.Kind, Name: r.Name, ContentType: r.ContentType, Bytes: r.Bytes, SHA256: r.Sha256,
		CreatedAt: time.UnixMilli(r.CreatedAt), UsedAt: time.UnixMilli(r.UsedAt)}
}

func (s *Store) AddMedia(ctx context.Context, now time.Time, it media.Item) (media.Item, error) {
	row, err := studiodb.New(s.tenant.write).AddMedia(ctx, studiodb.AddMediaParams{Kind: it.Kind, Name: it.Name, ContentType: it.ContentType,
		Bytes: it.Bytes, Sha256: it.SHA256, Now: now.UnixMilli()})
	if err != nil {
		return media.Item{}, err
	}
	return mediaItem(row), nil
}

func (s *Store) Media(ctx context.Context, id int64) (media.Item, error) {
	row, err := studiodb.New(s.tenant.read).Media(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return media.Item{}, media.ErrNotFound
	}
	if err != nil {
		return media.Item{}, err
	}
	return mediaItem(row), nil
}

func (s *Store) ListMedia(ctx context.Context, limit int) ([]media.Item, error) {
	rows, err := studiodb.New(s.tenant.read).ListMedia(ctx, int64(limit))
	if err != nil {
		return nil, err
	}
	out := make([]media.Item, 0, len(rows))
	for _, r := range rows {
		out = append(out, mediaItem(r))
	}
	return out, nil
}

func (s *Store) DeleteMedia(ctx context.Context, id int64) (bool, error) {
	n, err := studiodb.New(s.tenant.write).DeleteMedia(ctx, id)
	return n > 0, err
}

func (s *Store) MediaShaCount(ctx context.Context, sha string) (int64, error) {
	return studiodb.New(s.tenant.read).MediaShaCount(ctx, sha)
}

func (s *Store) MediaBytes(ctx context.Context) (int64, error) {
	return studiodb.New(s.tenant.read).MediaBytes(ctx)
}

func (s *Store) MediaSettings(ctx context.Context) (media.Settings, bool, error) {
	row, err := studiodb.New(s.tenant.read).MediaSettings(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return media.Settings{}, false, nil
	}
	if err != nil {
		return media.Settings{}, false, err
	}
	return media.Settings{Enabled: row.Enabled == 1, LimitBytes: row.LimitBytes}, true, nil
}

func (s *Store) SaveMediaSettings(ctx context.Context, set media.Settings) error {
	enabled := int64(0)
	if set.Enabled {
		enabled = 1
	}
	return studiodb.New(s.tenant.write).SaveMediaSettings(ctx, studiodb.SaveMediaSettingsParams{Enabled: enabled, LimitBytes: set.LimitBytes})
}
