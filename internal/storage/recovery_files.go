package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func recoveryPaths(ctx context.Context, request RecoveryRequest) (RecoveryRequest, error) {
	if request.RecoveryDir == "" {
		return RecoveryRequest{}, errors.New("dedicated recovery directory is required")
	}
	root, err := filepath.Abs(request.RecoveryDir)
	if err != nil {
		return RecoveryRequest{}, err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(root))
	if err != nil {
		return RecoveryRequest{}, err
	}
	request.RecoveryDir = filepath.Join(parent, filepath.Base(root))
	for _, input := range []*string{&request.SnapshotPath, &request.MasterKeyFile} {
		path, err := regularRecoveryPath(ctx, *input)
		if err != nil {
			return RecoveryRequest{}, err
		}
		relative, err := filepath.Rel(request.RecoveryDir, path)
		if err != nil || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))) {
			return RecoveryRequest{}, errors.New("recovery inputs must be outside the recovery directory")
		}
		*input = path
	}
	return request, nil
}

func regularRecoveryPath(ctx context.Context, path string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if path == "" {
		return "", errors.New("recovery input is required")
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.Join(err, errors.New("recovery input must be a regular file"))
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	return filepath.Abs(resolved)
}

func validateRecoveryDirectory(ctx context.Context, root string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.Join(err, errors.New("recovery directory must be a real directory"))
	}
	if runtime.GOOS == "linux" && info.Mode().Perm()&0o077 != 0 {
		return errors.New("recovery directory must have private permissions")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		switch entry.Name() {
		case "recovery.json", "recovery.json.tmp", "household.db", "household.db.tmp":
		default:
			return errors.New("unexpected file in recovery directory")
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			return errors.Join(err, errors.New("recovery artifacts must be regular files"))
		}
		if runtime.GOOS == "linux" && info.Mode().Perm()&0o077 != 0 {
			return errors.New("recovery artifacts must have private permissions")
		}
	}
	return nil
}

func recoveryKeyBinding(ctx context.Context, keyFile string) (string, error) {
	key, err := readRecoveryKey(ctx, keyFile)
	if err != nil {
		return "", err
	}
	defer clear(key)
	digest := sha256.Sum256(key)
	return hex.EncodeToString(digest[:]), nil
}

func readRecoveryKey(ctx context.Context, keyFile string) ([]byte, error) {
	path, err := regularRecoveryPath(ctx, keyFile)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	key, readErr := io.ReadAll(io.LimitReader(file, 33))
	if err := errors.Join(readErr, file.Close(), ctx.Err()); err != nil {
		clear(key)
		return nil, err
	}
	if len(key) != 32 {
		clear(key)
		return nil, errors.New("recovery requires the existing 32-byte master key")
	}
	return key, nil
}

func startRecoveryPin(ctx context.Context, root string, want RecoveryPin, syncDir recoverySync) (RecoveryPin, error) {
	report, err := readRecoveryPin(ctx, root)
	if errors.Is(err, os.ErrNotExist) {
		entries, readErr := os.ReadDir(root)
		if readErr != nil || len(entries) != 0 {
			return RecoveryPin{}, errors.Join(readErr, errors.New("nonempty recovery directory has no checkpoint"))
		}
		return want, saveRecoveryPin(ctx, root, want, syncDir)
	}
	if err != nil {
		return RecoveryPin{}, err
	}
	want.State = report.State
	if report != want {
		return RecoveryPin{}, errors.New("recovery checkpoint has a different source or key binding")
	}
	return report, nil
}

func readRecoveryPin(ctx context.Context, root string) (RecoveryPin, error) {
	if err := ctx.Err(); err != nil {
		return RecoveryPin{}, err
	}
	file, err := os.Open(filepath.Join(root, "recovery.json"))
	if err != nil {
		return RecoveryPin{}, err
	}
	raw, readErr := io.ReadAll(io.LimitReader(file, 4097))
	if err := errors.Join(readErr, file.Close(), ctx.Err()); err != nil {
		return RecoveryPin{}, err
	}
	var report RecoveryPin
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if len(raw) > 4096 || decoder.Decode(&report) != nil || decoder.Decode(new(any)) != io.EOF || !validRecoveryPin(report) {
		return RecoveryPin{}, errors.New("invalid recovery checkpoint")
	}
	return report, nil
}

func validRecoveryPin(report RecoveryPin) bool {
	source, sourceErr := hex.DecodeString(report.SourceSHA256)
	key, keyErr := hex.DecodeString(report.KeySHA256)
	return report.Version == 1 && report.SourceSchema == declaredSchema("tenant") && report.RestoreRequiresSignIn &&
		(report.State == "pinning" || report.State == "pinned") && sourceErr == nil && keyErr == nil && len(source) == 32 && len(key) == 32
}
