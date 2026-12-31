package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const maxRecoverySetFiles = 100000

func readRecoverySet(ctx context.Context, root string) (RecoverySet, error) {
	name := filepath.Join(root, "recovery-set.json")
	if _, err := regularRecoveryPath(ctx, name); err != nil {
		return RecoverySet{}, err
	}
	f, err := os.Open(name)
	if err != nil {
		return RecoverySet{}, err
	}
	raw, err := io.ReadAll(io.LimitReader(f, 32<<20+1))
	if err := errors.Join(err, f.Close(), ctx.Err()); err != nil {
		return RecoverySet{}, err
	}
	var set RecoverySet
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if len(raw) > 32<<20 || decoder.Decode(&set) != nil || decoder.Decode(new(any)) != io.EOF {
		return RecoverySet{}, errors.New("invalid recovery-set inventory")
	}
	if err := validateRecoverySet(set); err != nil {
		return RecoverySet{}, err
	}
	return set, nil
}

func validateRecoverySet(set RecoverySet) error {
	if !validRecoverySetHeader(set) {
		return errors.New("unsupported recovery-set inventory")
	}
	seen := make(map[string]bool)
	for _, f := range set.Files {
		if !validRecoverySetEntry(f) || seen[f.Path] {
			return errors.New("invalid recovery-set file")
		}
		seen[f.Path] = true
	}
	if !seen["master.key"] || !seen["original.db"] {
		return errors.New("recovery set lacks database or key")
	}
	for _, dir := range set.Directories {
		if !validRecoverySetPath(dir, true) || seen[dir] {
			return errors.New("invalid recovery-set directory")
		}
		seen[dir] = true
	}
	return nil
}

func validRecoverySetPath(name string, directory bool) bool {
	if name == "" || strings.Contains(name, "\\") || strings.Contains(name, ":") || path.Clean(name) != name || !fs.ValidPath(name) {
		return false
	}
	if !directory && (name == "original.db" || name == "master.key" || name == "catalog.db") {
		return true
	}
	return name == "artwork" && directory || name == "config-snapshots" && directory ||
		strings.HasPrefix(name, "artwork/") || strings.HasPrefix(name, "config-snapshots/")
}

func startRecoverySet(ctx context.Context, request CutoverRequest, report CutoverCheckpoint, syncDir recoverySync) (RecoverySet, error) {
	root := filepath.Join(request.DataDir, "cutover", "recovery-set")
	entries, err := os.ReadDir(root)
	if err != nil {
		return RecoverySet{}, err
	}
	for _, e := range entries {
		if e.Name() != "recovery-set.json.tmp" {
			return RecoverySet{}, errors.New("uncheckpointed recovery files")
		}
	}
	if err := captureRecoveryCatalog(ctx, request.DataDir, syncDir); err != nil {
		return RecoverySet{}, err
	}
	report.State = "frozen"
	set := RecoverySet{Version: 1, State: "copying", Checkpoint: report, Files: []recoverySetFile{}, Directories: []string{}}
	if err := inventoryRecoveryCore(ctx, request, &set); err != nil {
		return RecoverySet{}, err
	}
	for _, dir := range []string{"artwork", "config-snapshots"} {
		if err := inventoryRecoveryTree(ctx, request.DataDir, dir, &set); err != nil {
			return RecoverySet{}, err
		}
	}
	if err := validateRecoverySet(set); err != nil {
		return RecoverySet{}, err
	}
	return set, writeCutoverJSON(ctx, root, "recovery-set.json", set, syncDir)
}

func addRecoverySetFile(ctx context.Context, set *RecoverySet, source, name string) error {
	if len(set.Files)+len(set.Directories) >= maxRecoverySetFiles {
		return errors.New("recovery inventory limit exceeded")
	}
	if _, err := regularRecoveryPath(ctx, source); err != nil {
		return err
	}
	info, err := os.Lstat(source)
	if err != nil {
		return err
	}
	digest, err := fingerprintRecoverySetFile(ctx, source)
	if err != nil {
		return err
	}
	set.Files = append(set.Files, recoverySetFile{Path: name, Bytes: info.Size(), SHA256: digest})
	return nil
}

func inventoryRecoveryTree(ctx context.Context, root, dir string, set *RecoverySet) error {
	base := filepath.Join(root, dir)
	if _, err := os.Lstat(base); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return filepath.WalkDir(base, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return errors.New("recovery trees must not contain symlinks")
		}
		rel, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
		if len(set.Files)+len(set.Directories) >= maxRecoverySetFiles {
			return errors.New("recovery inventory limit exceeded")
		}
		if entry.IsDir() {
			set.Directories = append(set.Directories, filepath.ToSlash(rel))
			return nil
		}
		return addRecoverySetFile(ctx, set, name, filepath.ToSlash(rel))
	})
}

func recoverySetSource(request CutoverRequest, name string) string {
	switch name {
	case "original.db":
		return filepath.Join(request.DataDir, "cutover", "original.db")
	case "master.key":
		return request.MasterKeyFile
	case "catalog.db":
		return filepath.Join(request.DataDir, "cutover", "catalog-original.db")
	default:
		return filepath.Join(request.DataDir, filepath.FromSlash(name))
	}
}

func captureRecoveryCatalog(ctx context.Context, root string, syncDir recoverySync) error {
	target := filepath.Join(root, "cutover", "catalog-original.db")
	if _, err := regularRecoveryPath(ctx, target); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	source := filepath.Join(root, "catalog.db")
	if _, err := os.Lstat(source); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err := removeCutoverWork(ctx, target); err != nil {
		return err
	}
	db, err := openCutoverSource(ctx, source, false)
	if err != nil {
		return err
	}
	err = vacuumCutoverSnapshot(ctx, db, target, syncDir)
	return errors.Join(err, db.Close())
}

func validRecoverySetHeader(set RecoverySet) bool {
	return set.Version == 1 && (set.State == "copying" || set.State == "pinned") &&
		validCutoverCheckpoint(set.Checkpoint) && set.Checkpoint.State == "frozen" &&
		len(set.Files) >= 2 && len(set.Files)+len(set.Directories) <= maxRecoverySetFiles
}

func validRecoverySetEntry(f recoverySetFile) bool {
	return validRecoverySetPath(f.Path, false) && f.Bytes >= 0 && validCutoverDigest(f.SHA256)
}

func inventoryRecoveryCore(ctx context.Context, request CutoverRequest, set *RecoverySet) error {
	for _, name := range []string{"original.db", "master.key", "catalog.db"} {
		source := recoverySetSource(request, name)
		if name == "catalog.db" {
			if _, err := os.Lstat(source); errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err := validateRecoveryCatalog(ctx, source); err != nil {
				return err
			}
		}
		if err := addRecoverySetFile(ctx, set, source, name); err != nil {
			return err
		}
	}

	return nil
}

func validateRecoveryCatalog(ctx context.Context, name string) error {
	db, err := openImmutableDatabase(ctx, name, declaredSchema("catalog"))
	if err != nil {
		return err
	}
	return errors.Join(checkPreparedIntegrity(ctx, db), db.Close())
}
