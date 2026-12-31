package storage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
)

var ErrSeparatedLayout = errors.New("owner-store or cutover artifacts require a supported separated runtime; combined storage refused")

// The combined opener must never initialize a parallel credential store beside
// owner files or fall back to an older combined grant after an activation marker.
// Even malformed markers and dangling symlinks block this transitional opener. The
// Studio store (studio.db) holds no credential and lives beside every layout.
func requireCombinedLayout(ctx context.Context, root string) error {
	for _, name := range []string{"local-layout.json", "local-layout.json.tmp", "active-layout.json", "active-layout.json.tmp", "cutover", "restore-in-progress", "restore-in-progress.tmp", "preparation.json", "recovery.json", "foundation.db", "account.db", "library.db", "players.db"} {
		if err := ctx.Err(); err != nil {
			return err
		}
		_, err := os.Lstat(filepath.Join(root, name))
		if err == nil {
			return ErrSeparatedLayout
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}
