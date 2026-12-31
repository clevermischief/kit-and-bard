package storage

import (
	"context"

	"kitandbard/internal/library"
	"kitandbard/internal/storage/librarydb"
)

func (s *Store) CardPhotos(ctx context.Context) (map[string]library.PhotoRef, error) {
	rows, err := librarydb.New(s.tenant.read).CardPhotoRefs(ctx)
	if err != nil {
		return nil, err
	}
	refs := make(map[string]library.PhotoRef, len(rows))
	for _, row := range rows {
		refs[row.CardID] = library.PhotoRef{Key: row.PhotoKey, Preferred: row.Preferred != 0}
	}
	return refs, nil
}

func (s *Store) CardPhoto(ctx context.Context, key string) ([]byte, error) {
	return librarydb.New(s.tenant.read).CardPhotoBytes(ctx, key)
}

// Each statement checks the previous version as part of its write. The membership
// foreign key also removes the household picture when a membership goes away.
func (s *Store) ChangeCardPhoto(ctx context.Context, c library.PhotoChange) error {
	q := librarydb.New(s.tenant.write)
	var changed int64
	var err error
	switch c.Action {
	case "save":
		if c.Previous == "" {
			changed, err = q.InsertCardPhoto(ctx, librarydb.InsertCardPhotoParams{CardID: c.CardID, PhotoKey: c.Key, Jpeg: c.JPEG})
		} else {
			changed, err = q.ReplaceCardPhoto(ctx, librarydb.ReplaceCardPhotoParams{CardID: c.CardID, PreviousKey: c.Previous, PhotoKey: c.Key, Jpeg: c.JPEG})
		}
	case "digital", "photo":
		var preferred int64
		if c.Action == "photo" {
			preferred = 1
		}
		changed, err = q.ChooseCardPhoto(ctx, librarydb.ChooseCardPhotoParams{CardID: c.CardID, PreviousKey: c.Previous, PhotoKey: c.Key, Preferred: preferred})
	case "delete":
		changed, err = q.RemoveCardPhoto(ctx, librarydb.RemoveCardPhotoParams{CardID: c.CardID, PreviousKey: c.Previous})
	default:
		return library.ErrPhotoChanged
	}
	if err != nil {
		return err
	}
	if changed != 1 {
		return library.ErrPhotoChanged
	}
	return nil
}
