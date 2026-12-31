// Package instancelock enforces single-process ownership of a data directory.
package instancelock

import (
	"context"
	"errors"
	"os"
	"path/filepath"
)

var ErrBusy = errors.New("data directory is already owned by another process; stop it before retrying")

// Lock owns an OS-held lock. Its file must never be removed or replaced.
// The operating system releases ownership even after an unclean process exit.
type Lock struct{ file *os.File }

func Acquire(ctx context.Context, root string) (*Lock, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if root == "" {
		return nil, errors.New("data directory is required")
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(root, ".instance.lock")
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return nil, errors.New("instance lock must be a regular file")
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := validateFile(ctx, path, f); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	if err := acquire(ctx, f); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	if err := ctx.Err(); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return &Lock{file: f}, nil
}

func validateFile(ctx context.Context, path string, f *os.File) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	actual, err := f.Stat()
	if err != nil {
		return err
	}
	named, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !named.Mode().IsRegular() || !os.SameFile(actual, named) {
		return errors.New("instance lock was replaced")
	}
	return nil
}

func (l *Lock) Close() error { return l.file.Close() }
