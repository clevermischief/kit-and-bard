package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// backup creates a consistent private SQLite snapshot before a schema upgrade.
// Each database retains its three most recent pre-migration snapshots.
func backup(ctx context.Context, db *sql.DB, dir, label string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, label+"-*.db")
	if err != nil {
		return err
	}
	path := f.Name()
	if err := f.Close(); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	if _, err := db.ExecContext(ctx, mustSQL("sql/backup.sql"), path); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return pruneBackups(dir, label, path)
}

func pruneBackups(dir, label, current string) error {
	paths, err := filepath.Glob(filepath.Join(dir, label+"-*.db"))
	if err != nil {
		return err
	}
	type snapshot struct {
		path string
		info os.FileInfo
	}
	var previous []snapshot
	for _, path := range paths {
		if path == current {
			continue
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("backup path is not a regular file: %s", path)
		}
		previous = append(previous, snapshot{path, info})
	}
	sort.Slice(previous, func(i, j int) bool {
		return previous[i].info.ModTime().After(previous[j].info.ModTime())
	})
	for i := 2; i < len(previous); i++ {
		if err := os.Remove(previous[i].path); err != nil {
			return err
		}
	}
	return nil
}
