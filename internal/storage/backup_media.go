package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"strings"

	"kitandbard/internal/media"
	"kitandbard/internal/storage/studiodb"
)

// ErrBackupMedia prevents offering a restore that lists missing or damaged originals.
var ErrBackupMedia = errors.New("studio files could not be backed up")

// Read the frozen copy, without the UI's list limit. Never sweep the directory:
// an external media volume may also hold unrelated files or incomplete uploads.
func copyStudioFiles(ctx context.Context, db *sql.DB, from, to string) error {
	items, err := studiodb.New(db).ListMedia(ctx, -1)
	if err != nil || len(items) == 0 {
		return err
	}
	src, err := os.OpenRoot(from)
	if err != nil {
		return ErrBackupMedia
	}
	defer func() { _ = src.Close() }()
	if err := os.Mkdir(to, 0o700); err != nil {
		return err
	}
	dst, err := os.OpenRoot(to)
	if err != nil {
		return err
	}
	defer func() { _ = dst.Close() }()
	copied := make(map[string]int64)
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return err
		}
		if size, ok := copied[item.Sha256]; ok && size == item.Bytes {
			continue
		}
		if err := copyOriginal(ctx, src, dst, item.Sha256, item.Bytes); err != nil {
			return err
		}
		copied[item.Sha256] = item.Bytes
	}
	return nil
}

func checkOriginal(src *os.Root, name string, size int64) error {
	if len(name) != sha256.Size*2 || name != strings.ToLower(name) || size <= 0 || size > media.MaxAudioBytes {
		return ErrBackupMedia
	}
	if _, err := hex.DecodeString(name); err != nil {
		return ErrBackupMedia
	}
	info, err := src.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() != size {
		return ErrBackupMedia
	}
	return nil
}

func copyOriginal(ctx context.Context, src, dst *os.Root, name string, size int64) error {
	if err := checkOriginal(src, name, size); err != nil {
		return err
	}
	in, err := src.Open(name)
	if err != nil {
		return ErrBackupMedia
	}
	defer func() { _ = in.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = in.Close() })
	defer stop()
	out, err := dst.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return ErrBackupMedia
	}
	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(out, h), io.LimitReader(in, size+1))
	closeErr := out.Close()
	if err := ctx.Err(); err != nil {
		return err
	}
	if copyErr != nil || closeErr != nil || n != size || hex.EncodeToString(h.Sum(nil)) != name {
		return ErrBackupMedia
	}
	return nil
}
