package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"

	"kitandbard/internal/storage/studiodb"
)

// Bind reset to the Studio index, never a recursive traversal of the configured mount.
func resetOriginals(ctx context.Context, root, dir string) error {
	if dir == "" {
		dir = filepath.Join(root, "studio-media")
	}
	exists, err := verifyHouseholdDir(dir)
	if err != nil || !exists {
		return err
	}
	if err = checkMediaLocation(root, dir); err != nil {
		return err
	}
	path := filepath.Join(root, "studio.db")
	exists, err = pathExists(path)
	if err != nil || !exists {
		return err
	}
	if _, err = regularRecoveryPath(ctx, path); err != nil {
		return err
	}
	db, err := openDatabase(ctx, path)
	if err != nil {
		return err
	}
	defer func() { _ = db.close(context.WithoutCancel(ctx)) }()
	items, err := studiodb.New(db.read).ListMedia(ctx, -1)
	if err != nil {
		return err
	}
	media, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = media.Close() }()
	for _, item := range items {
		if err = removeOriginal(ctx, media, item); err != nil {
			return err
		}
	}
	return nil
}

// ValidateResetMedia checks the mount before scheduling a destructive operation.
func ValidateResetMedia(ctx context.Context, root, dir string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if dir == "" {
		dir = filepath.Join(root, "studio-media")
	}
	exists, err := verifyHouseholdDir(dir)
	if err != nil || !exists {
		return err
	}
	data, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	return checkMediaLocation(data, dir)
}

func checkMediaLocation(root, dir string) error {
	data, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	target, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	resolved, err := filepath.EvalSymlinks(target)
	if err != nil {
		return err
	}
	if resolved != target || filepath.Dir(target) == target || inside(target, data) || (inside(data, target) && target != filepath.Join(data, "studio-media")) {
		return errors.New("use a dedicated Studio folder outside the data directory or its default studio-media folder")
	}
	return nil
}

func inside(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && filepath.IsLocal(rel)
}

func removeOriginal(ctx context.Context, root *os.Root, item studiodb.StudioMedium) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	name := item.Sha256
	if err := checkOriginal(root, name, item.Bytes); err != nil {
		if _, statErr := root.Lstat(name); errors.Is(statErr, os.ErrNotExist) {
			return nil
		}
		return errors.New("studio original does not match the file index")
	}
	f, err := root.Open(name)
	if err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = f.Close() })
	defer stop()
	h := sha256.New()
	_, copyErr := io.Copy(h, io.LimitReader(f, item.Bytes+1))
	before, statErr := f.Stat()
	closeErr := f.Close()
	if err = errors.Join(copyErr, statErr, closeErr, ctx.Err()); err != nil {
		return err
	}
	after, err := root.Lstat(name)
	if err != nil || !os.SameFile(before, after) || hex.EncodeToString(h.Sum(nil)) != name {
		return errors.New("studio original changed during reset")
	}
	return root.Remove(name)
}
