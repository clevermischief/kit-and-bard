package storage

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

func saveRecoveryPin(ctx context.Context, root string, report RecoveryPin, syncDir recoverySync) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	raw, err := json.Marshal(report)
	if err != nil {
		return err
	}
	path := filepath.Join(root, "recovery.json.tmp")
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(raw)
	if err := errors.Join(writeErr, file.Sync(), file.Close(), ctx.Err()); err != nil {
		return err
	}
	if err := os.Rename(path, filepath.Join(root, "recovery.json")); err != nil {
		return err
	}
	return syncDir(ctx, root)
}

func copyRecoverySnapshot(ctx context.Context, request RecoveryRequest, syncDir recoverySync) error {
	// Only a matching durable pinning checkpoint authorizes replacing these
	// inactive artifacts. A pinned snapshot is verified, never rebuilt.
	path := filepath.Join(request.RecoveryDir, "household.db")
	for _, name := range []string{path, path + ".tmp"} {
		if err := os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	source, err := os.Open(request.SnapshotPath)
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()
	target, err := os.OpenFile(path+".tmp", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	copyErr := copyRecoveryBytes(ctx, target, source)
	if err := errors.Join(copyErr, target.Sync(), target.Close(), ctx.Err()); err != nil {
		return err
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		return err
	}
	return syncDir(ctx, request.RecoveryDir)
}

func copyRecoveryBytes(ctx context.Context, target io.Writer, source io.Reader) error {
	buffer := make([]byte, 64<<10)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, readErr := source.Read(buffer)
		if n > 0 {
			written, err := target.Write(buffer[:n])
			if err != nil {
				return err
			}
			if written != n {
				return io.ErrShortWrite
			}
		}
		if errors.Is(readErr, io.EOF) {
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}
