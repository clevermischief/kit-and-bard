package vault

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// LoadKey reads a private master-key file, or atomically creates it on a new
// instance. Never allow creation when the database already has encrypted tokens.
func LoadKey(ctx context.Context, path string, create bool, random io.Reader) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key, err := os.ReadFile(path)
	if err == nil {
		if len(key) != 32 {
			return nil, errors.New("invalid master key file; restore the original 32-byte key")
		}
		return key, nil
	}
	if !errors.Is(err, os.ErrNotExist) || !create {
		return nil, errors.New("master key unavailable; restore it before starting")
	}
	return createKey(ctx, path, random)
}

func createKey(ctx context.Context, path string, random io.Reader) ([]byte, error) {
	key := make([]byte, 32)
	if _, err := io.ReadFull(random, key); err != nil {
		return nil, errors.New("cannot generate master key")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".master-key-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, writeErr := f.Write(key)
	syncErr := f.Sync()
	closeErr := f.Close()
	if err := errors.Join(writeErr, syncErr, closeErr, ctx.Err()); err != nil {
		return nil, err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return nil, err
	}
	return key, nil
}
