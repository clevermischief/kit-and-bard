package storage

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"kitandbard/internal/storage/studiodb"
)

// The Studio owner store is DATA_DIR/studio.db in every layout: combined, fresh
// independent and activated. It holds no credential and no audio, and it is outside the
// combined-to-owner cutover, which never held Studio data. A new store is built under a
// temporary name and renamed into place only when complete, so a partly created file is
// never adopted; a leftover temporary file is removed.
const studioFile = "studio.db"

var studioSidecars = []string{"", "-wal", "-shm", "-journal"} //nolint:gochecknoglobals // Immutable SQLite file suffixes.

// openStudioOwner opens, creating if needed, and validates the Studio store.
func openStudioOwner(ctx context.Context, root string) (*Store, error) {
	path := filepath.Join(root, studioFile)
	if err := removeStudioTemporary(path + ".tmp"); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		if err := createStudioOwner(ctx, root, path); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	if _, err := regularRecoveryPath(ctx, path); err != nil {
		return nil, err
	}
	db, err := openDatabase(ctx, path)
	if err != nil {
		return nil, err
	}
	err = upgradeRuntimeOwner(ctx, db, "studio", root)
	if err == nil {
		err = validateRuntimeOwner(ctx, db, "studio")
	}
	if err == nil {
		err = migrateCardHistory(ctx, db)
	}
	if err != nil {
		return nil, errors.Join(err, db.close(context.WithoutCancel(ctx)))
	}
	return &Store{tenant: db, owner: "studio"}, nil
}

func createStudioOwner(ctx context.Context, root, path string) error {
	temporary := path + ".tmp"
	if err := os.MkdirAll(root, 0o700); err != nil {
		return err
	}
	db, err := openDatabase(ctx, temporary)
	if err != nil {
		return errors.Join(err, removeStudioTemporary(temporary))
	}
	err = initializeLocalOwner(ctx, db, "studio", true)
	if closeErr := db.close(context.WithoutCancel(ctx)); err == nil {
		err = closeErr
	}
	for _, suffix := range studioSidecars[1:] {
		if _, statErr := os.Lstat(temporary + suffix); err == nil && !errors.Is(statErr, os.ErrNotExist) {
			err = errors.New("studio store was not checkpointed before publication")
		}
	}
	if err == nil {
		err = os.Rename(temporary, path)
	}
	if err != nil {
		return errors.Join(err, removeStudioTemporary(temporary))
	}
	return syncLocalDirectory(ctx, root)
}

// removeStudioTemporary deletes an unpublished store and its SQLite side files. Nothing
// but createStudioOwner writes there, and it never held household data.
func removeStudioTemporary(temporary string) error {
	var result error
	for _, suffix := range studioSidecars {
		if err := os.Remove(temporary + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			result = errors.Join(result, err)
		}
	}
	return result
}

// StudioDraftCount is a cheap probe that the Studio store answers.
func (s *Store) StudioDraftCount(ctx context.Context) (int64, error) {
	return studiodb.New(s.tenant.read).StudioDraftCount(ctx)
}
