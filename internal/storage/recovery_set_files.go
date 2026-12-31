package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

func copyRecoverySet(ctx context.Context, request CutoverRequest, set RecoverySet, syncDir recoverySync) error {
	root := filepath.Join(request.DataDir, "cutover", "recovery-set")
	if err := createRecoverySetDirectories(ctx, root, set.Directories, syncDir); err != nil {
		return err
	}
	for _, entry := range set.Files {
		target := filepath.Join(root, filepath.FromSlash(entry.Path))
		if err := matchRecoverySetFile(ctx, target, entry); err == nil {
			continue
		}
		if err := copyRecoverySetFile(ctx, recoverySetSource(request, entry.Path), target, entry, syncDir); err != nil {
			return err
		}
	}
	return nil
}

func createRecoverySetDirectories(ctx context.Context, root string, dirs []string, syncDir recoverySync) error {
	for _, dir := range dirs {
		if err := makeCutoverDirectory(ctx, filepath.Join(root, filepath.FromSlash(dir)), syncDir); err != nil {
			return err
		}
		// A previous interrupted copy may have renamed a child file before sync failed.
		if err := syncDir(ctx, filepath.Join(root, filepath.FromSlash(dir))); err != nil {
			return err
		}

	}
	return nil
}

func matchRecoverySetFile(ctx context.Context, name string, want recoverySetFile) error {
	if _, err := regularRecoveryPath(ctx, name); err != nil {
		return err
	}
	info, err := os.Lstat(name)
	if err != nil {
		return err
	}
	if info.Size() != want.Bytes {
		return errors.New("recovery file size differs")
	}
	digest, err := fingerprintRecoverySetFile(ctx, name)
	if err != nil {
		return err
	}
	if digest != want.SHA256 {
		return errors.New("recovery file checksum differs")
	}
	return nil
}

func copyRecoverySetFile(ctx context.Context, source, target string, entry recoverySetFile, syncDir recoverySync) error {
	if err := matchRecoverySetFile(ctx, source, entry); err != nil {
		return err
	}
	for _, name := range []string{target, target + ".tmp"} {
		if _, err := regularRecoveryPath(ctx, name); err == nil {
			if err := os.Remove(name); err != nil {
				return err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer func() { _ = input.Close() }()
	output, err := os.OpenFile(target+".tmp", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	copyErr := copyRecoveryBytes(ctx, output, input)
	if err := errors.Join(copyErr, output.Sync(), output.Close(), ctx.Err()); err != nil {
		return err
	}
	if err := matchRecoverySetFile(ctx, target+".tmp", entry); err != nil {
		return err
	}
	if err := os.Rename(target+".tmp", target); err != nil {
		return err
	}
	return syncDir(ctx, filepath.Dir(target))
}

func verifyRecoverySetFiles(ctx context.Context, root string, set RecoverySet) error {
	allowed := map[string]bool{"recovery-set.json": true, "checkpoint.json": true}
	for _, entry := range set.Files {
		if err := matchRecoverySetFile(ctx, filepath.Join(root, filepath.FromSlash(entry.Path)), entry); err != nil {
			return err
		}
		if entry.Path == "catalog.db" {
			if err := validateRecoveryCatalog(ctx, filepath.Join(root, "catalog.db")); err != nil {
				return err
			}
		}
		allowed[entry.Path] = true
	}
	for _, dir := range set.Directories {
		if err := validateCutoverDirectory(ctx, filepath.Join(root, filepath.FromSlash(dir))); err != nil {
			return err
		}
		allowed[dir] = true
	}
	if err := checkRecoverySetTree(ctx, root, allowed); err != nil {
		return err
	}
	request := CombinedRecoveryRequest{CutoverDir: root, MasterKeyFile: filepath.Join(root, "master.key"), Destination: "validation-only"}
	report, err := validateCombinedRecovery(ctx, request)
	if err != nil {
		return err
	}
	if report != set.Checkpoint {
		return errors.New("recovery checkpoint differs from inventory")
	}
	return nil
}

func checkRecoverySetTree(ctx context.Context, root string, allowed map[string]bool) error {
	return filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if name == root {
			return nil
		}
		rel, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
		if !allowed[filepath.ToSlash(rel)] || entry.Type()&os.ModeSymlink != 0 {
			return errors.New("unexpected recovery-set artifact")
		}
		return checkRecoverySetPermissions(ctx, entry)
	})
}

func copyRecoverySetToDestination(ctx context.Context, root, target string, set RecoverySet, syncDir recoverySync) error {
	if err := createRecoverySetDirectories(ctx, target, set.Directories, syncDir); err != nil {
		return err
	}
	for _, entry := range set.Files {
		if entry.Path == "original.db" {
			continue
		}
		source := filepath.Join(root, filepath.FromSlash(entry.Path))
		destination := filepath.Join(target, filepath.FromSlash(entry.Path))
		if err := copyRecoverySetFile(ctx, source, destination, entry, syncDir); err != nil {
			return err
		}
	}
	return nil
}

func fingerprintRecoverySetFile(ctx context.Context, name string) (string, error) {
	if _, err := regularRecoveryPath(ctx, name); err != nil {
		return "", err
	}
	f, err := os.Open(name)
	if err != nil {
		return "", err
	}
	digest := sha256.New()
	err = copyRecoveryBytes(ctx, digest, f)
	if err := errors.Join(err, f.Close()); err != nil {
		return "", err
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

func checkRecoverySetPermissions(ctx context.Context, entry fs.DirEntry) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := entry.Info()
	if err != nil {
		return err
	}
	if runtime.GOOS == "linux" && info.Mode().Perm()&0o077 != 0 {
		return errors.New("recovery-set artifacts must be private")
	}
	return nil
}

// Before activation, no writer is allowed to change the filesystem side of the
// frozen installation. Active retries deliberately skip this live-source check.
func verifyRecoverySetInputs(ctx context.Context, request CutoverRequest, set RecoverySet) error {
	for _, entry := range set.Files {
		if err := matchRecoverySetFile(ctx, recoverySetSource(request, entry.Path), entry); err != nil {
			return err
		}
	}
	current := RecoverySet{}
	for _, dir := range []string{"artwork", "config-snapshots"} {
		if err := inventoryRecoveryTree(ctx, request.DataDir, dir, &current); err != nil {
			return err
		}
	}
	return validateRecoveryTreeInputNames(set, current)
}

func validateRecoveryTreeInputNames(set, current RecoverySet) error {
	expected := make(map[string]bool)
	for _, entry := range set.Files {
		if entry.Path != "original.db" && entry.Path != "master.key" && entry.Path != "catalog.db" {
			expected[entry.Path] = true
		}
	}
	for _, dir := range set.Directories {
		expected[dir] = true
	}
	if len(expected) != len(current.Files)+len(current.Directories) {
		return errors.New("frozen filesystem inventory changed")
	}
	for _, entry := range current.Files {
		if !expected[entry.Path] {
			return errors.New("unlisted filesystem input")
		}
	}
	for _, dir := range current.Directories {
		if !expected[dir] {
			return errors.New("unlisted filesystem directory")
		}
	}
	return nil
}
