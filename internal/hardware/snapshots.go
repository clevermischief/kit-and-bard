package hardware

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"kitandbard/internal/yoto"
)

// SaveSnapshot stores private full-block rollback evidence. It never returns a
// filename or raw configuration to the browser. Failure prevents the write.
func SaveSnapshot(ctx context.Context, root, id string, now time.Time, cfg yoto.DeviceConfig) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !validConfig(cfg) {
		return ErrUnavailable
	}
	dir := snapshotDirectory(root, id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, fmt.Sprintf("%020d-*.tmp", now.UnixNano()))
	if err != nil {
		return err
	}
	tmp := file.Name()
	defer func() { _ = os.Remove(tmp) }()
	_, writeErr := file.Write(raw)
	syncErr, closeErr := file.Sync(), file.Close()
	if err := errors.Join(writeErr, syncErr, closeErr, ctx.Err()); err != nil {
		return err
	}
	if err := os.Rename(tmp, strings.TrimSuffix(tmp, ".tmp")+".json"); err != nil {
		return err
	}
	return pruneSnapshots(ctx, dir)
}

func pruneSnapshots(ctx context.Context, dir string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() && entry.Name() != "undo.json" && strings.HasSuffix(entry.Name(), ".json") {
			names = append(names, entry.Name())
		}
	}
	slices.Sort(names)
	for _, name := range names[:max(0, len(names)-30)] {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return nil
}

func snapshotDirectory(root, id string) string {
	sum := sha256.Sum256([]byte(id))
	return filepath.Join(root, hex.EncodeToString(sum[:]))
}

// CountPlayerSnapshots returns the number of stored snapshot and undo files for a player.
func CountPlayerSnapshots(ctx context.Context, root, id string) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if root == "" || id == "" {
		return 0, nil
	}
	dir := snapshotDirectory(root, id)
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return 0, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") {
			count++
		}
	}
	return count, nil
}

// ForgetPlayerSnapshots deletes one player's private config snapshots and undo journal
// without following symlinks.
func ForgetPlayerSnapshots(ctx context.Context, root, id string) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if root == "" || id == "" {
		return 0, nil
	}
	dir := snapshotDirectory(root, id)
	exists, err := verifySnapshotDir(dir)
	if err != nil || !exists {
		return 0, err
	}
	removed, err := removeSnapshotEntries(ctx, dir)
	if err != nil {
		return removed, err
	}
	if err := os.Remove(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
		return removed, err
	}
	return removed, nil
}

func verifySnapshotDir(dir string) (bool, error) {
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return false, errors.New("refusing to remove non-directory snapshot path")
	}
	return true, nil
}

func removeSnapshotEntries(ctx context.Context, dir string) (int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return removed, err
		}
		if err := removeSingleSnapshot(filepath.Join(dir, entry.Name())); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}

func removeSingleSnapshot(target string) error {
	fi, err := os.Lstat(target)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 || fi.IsDir() {
		return errors.New("refusing to remove unexpected snapshot entry")
	}
	if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func atomicPrivateFile(ctx context.Context, path string, raw []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".undo-*.tmp")
	if err != nil {
		return err
	}
	tmp := file.Name()
	defer func() { _ = os.Remove(tmp) }()
	_, writeErr := file.Write(raw)
	err = errors.Join(writeErr, file.Sync(), file.Close(), ctx.Err())
	if err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
