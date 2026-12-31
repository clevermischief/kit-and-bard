package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// migratedTemplate is a combined store opened once and closed: every migration applied, with
// the pre-migration backups a fresh open writes. openTestStore copies it into an empty root,
// so a test does not run the migrations again. Each open applied them all (about 90 ms
// natively, most of the package's race-detector time). Tests of
// migrating itself call Open on their own roots.
var migratedTemplate string

func TestMain(m *testing.M) {
	os.Exit(runWithTemplate(m))
}

func runWithTemplate(m *testing.M) int {
	dir, err := os.MkdirTemp("", "kitandbard-storage-template-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = os.RemoveAll(dir) }()
	s, err := Open(context.Background(), dir)
	if err == nil {
		err = s.Close(context.Background())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "migrated template:", err)
		return 1
	}
	migratedTemplate = dir
	return m.Run()
}

// seedMigrated copies the migrated template into root when root is missing or empty.
func seedMigrated(t *testing.T, root string) {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	if len(entries) > 0 {
		return
	}
	if err := copyTree(migratedTemplate, root); err != nil {
		t.Fatal(err)
	}
}

func copyTree(from, to string) error {
	return filepath.WalkDir(from, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		target := filepath.Join(to, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		return copyFile(path, target)
	})
}

func copyFile(from, to string) (err error) {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, in.Close()) }()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, out.Close()) }()
	_, err = io.Copy(out, in)
	return err
}
