package storage

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func cutoverPaths(ctx context.Context, request CutoverRequest) (CutoverRequest, error) {
	if err := ctx.Err(); err != nil {
		return CutoverRequest{}, err
	}
	if request.DataDir == "" {
		return CutoverRequest{}, errors.New("existing data directory is required")
	}
	root, err := filepath.Abs(request.DataDir)
	if err != nil {
		return CutoverRequest{}, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return CutoverRequest{}, err
	}
	key, err := regularRecoveryPath(ctx, request.MasterKeyFile)
	if err != nil {
		return CutoverRequest{}, err
	}
	request.DataDir, request.MasterKeyFile = root, key
	relative, err := filepath.Rel(filepath.Join(root, "cutover"), key)
	if err != nil || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))) {
		return CutoverRequest{}, errors.New("master key must remain outside the cutover directory")
	}
	return request, nil
}

func requireCutoverInputLayout(ctx context.Context, root string) error {
	// No independent owner/vault files may coexist with this combined input.
	for _, name := range []string{"local-layout.json", "local-layout.json.tmp", "foundation.db", "account.db", "library.db", "players.db", "preparation.json", "recovery.json", "restore-in-progress", "restore-in-progress.tmp"} {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := os.Lstat(filepath.Join(root, name)); !errors.Is(err, os.ErrNotExist) {
			return errors.Join(err, ErrSeparatedLayout)
		}
	}
	if _, err := os.Lstat(filepath.Join(root, "cutover")); errors.Is(err, os.ErrNotExist) {
		return requireCombinedLayout(ctx, root)
	} else if err != nil {
		return err
	}
	return nil
}

func makeCutoverDirectory(ctx context.Context, root string, syncDir recoverySync) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Mkdir(root, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if err := validateCutoverDirectory(ctx, root); err != nil {
		return err
	}
	return syncDir(ctx, filepath.Dir(root))
}

func validateCutoverDirectory(ctx context.Context, root string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.Join(err, errors.New("cutover requires a real directory"))
	}
	if runtime.GOOS == "linux" && info.Mode().Perm()&0o077 != 0 {
		return errors.New("cutover directory must be private")
	}
	return nil
}

func readCutoverJSON(ctx context.Context, path string, target any) error {
	if _, err := regularRecoveryPath(ctx, path); err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	raw, readErr := io.ReadAll(io.LimitReader(f, 4097))
	if err := errors.Join(readErr, f.Close(), ctx.Err()); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if len(raw) > 4096 || decoder.Decode(target) != nil || decoder.Decode(new(any)) != io.EOF {
		return errors.New("invalid cutover metadata")
	}
	return nil
}

func writeCutoverJSON(ctx context.Context, root, name string, value any, syncDir recoverySync) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	path := filepath.Join(root, name+".tmp")
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(raw)
	if err := errors.Join(writeErr, f.Sync(), f.Close(), ctx.Err()); err != nil {
		return err
	}
	if err := os.Rename(path, filepath.Join(root, name)); err != nil {
		return err
	}
	return syncDir(ctx, root)
}

func validCutoverDigest(value string) bool {
	raw, err := hex.DecodeString(value)
	return err == nil && len(raw) == 32
}

func startCutover(ctx context.Context, root, key string, syncDir recoverySync) (CutoverCheckpoint, error) {
	binding, err := recoveryKeyBinding(ctx, key)
	if err != nil {
		return CutoverCheckpoint{}, err
	}
	var report CutoverCheckpoint
	err = readCutoverJSON(ctx, filepath.Join(root, "checkpoint.json"), &report)
	if errors.Is(err, os.ErrNotExist) {
		entries, err := os.ReadDir(root)
		if err != nil {
			return CutoverCheckpoint{}, err
		}
		// An interrupted first checkpoint has not authorized any database writes.
		for _, entry := range entries {
			if entry.Name() != "checkpoint.json.tmp" {
				return CutoverCheckpoint{}, errors.New("cutover artifacts have no checkpoint")
			}
		}
		report = CutoverCheckpoint{Version: 1, State: "capturing", KeySHA256: binding, RestoreRequiresSignIn: true}
		return report, writeCutoverJSON(ctx, root, "checkpoint.json", report, syncDir)
	}
	if err != nil {
		return CutoverCheckpoint{}, err
	}
	if !validCutoverCheckpoint(report) || report.KeySHA256 != binding {
		return CutoverCheckpoint{}, errors.New("invalid cutover checkpoint or changed master key")
	}
	return report, nil
}

func validCutoverCheckpoint(report CutoverCheckpoint) bool {
	if report.Version != 1 || !report.RestoreRequiresSignIn || !validCutoverDigest(report.KeySHA256) {
		return false
	}
	switch report.State {
	case "capturing":
		return report.OriginalSchema == 0 && report.OriginalSHA256 == "" && report.SourceSHA256 == ""
	case "captured":
		return report.OriginalSchema >= 1 && report.OriginalSchema <= declaredSchema("tenant") && validCutoverDigest(report.OriginalSHA256) && report.SourceSHA256 == ""
	case "frozen", "verified":
		return report.OriginalSchema >= 1 && report.OriginalSchema <= declaredSchema("tenant") && validCutoverDigest(report.OriginalSHA256) && validCutoverDigest(report.SourceSHA256)
	default:
		return false
	}
}
