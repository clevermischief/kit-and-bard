package storage

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// ResetConfirmPhrase is the exact phrase required before clearing Yoto/household data.
const ResetConfirmPhrase = "I understand. Reset my data"

// ResetPendingFile marks a Yoto-data reset to finish on startup before any worker runs.
const ResetPendingFile = "reset-pending.json"

type resetPendingMarker struct {
	Version   int      `json:"version"`
	CreatedAt int64    `json:"created_at"`
	Done      []string `json:"done"`
}

// WriteResetPending atomically records a pending Yoto-data reset inside dataDir.
func WriteResetPending(ctx context.Context, dataDir string, now time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if dataDir == "" {
		return errors.New("data directory is required")
	}
	marker := resetPendingMarker{Version: 1, CreatedAt: now.UnixMilli(), Done: []string{}}
	return writeCutoverJSON(ctx, dataDir, ResetPendingFile, marker, syncLocalDirectory)
}

// FinishPendingReset completes a staged Yoto-data reset before normal runtime startup.
// Foundation tables (admin users and sessions), master.key, and layout manifests are preserved.
// Each step is checkpointed in reset-pending.json so an interrupted reset resumes safely.
func FinishPendingReset(ctx context.Context, dataDir, mediaDir string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if dataDir == "" {
		return false, errors.New("data directory is required")
	}
	root, err := filepath.Abs(dataDir)
	if err != nil {
		return false, err
	}
	marker, exists, err := loadResetMarker(ctx, root)
	if err != nil || !exists {
		return false, err
	}
	if err := runResetSteps(ctx, root, mediaDir, &marker); err != nil {
		return false, err
	}
	if err := os.Remove(filepath.Join(root, ResetPendingFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	return true, nil
}

func loadResetMarker(ctx context.Context, root string) (resetPendingMarker, bool, error) {
	markerPath := filepath.Join(root, ResetPendingFile)
	if _, err := os.Lstat(markerPath); errors.Is(err, os.ErrNotExist) {
		return resetPendingMarker{}, false, nil
	} else if err != nil {
		return resetPendingMarker{}, false, err
	}
	var marker resetPendingMarker
	if err := readCutoverJSON(ctx, markerPath, &marker); err != nil {
		return marker, false, err
	}
	if marker.Version != 1 {
		return marker, false, errors.New("unsupported reset marker version")
	}
	return marker, true, nil
}

func runResetSteps(ctx context.Context, root, mediaDir string, marker *resetPendingMarker) error {
	steps, err := planResetSteps(ctx, root, mediaDir)
	if err != nil {
		return err
	}
	for _, step := range steps {
		if slices.Contains(marker.Done, step.id) {
			continue
		}
		if err := step.run(ctx); err != nil {
			return fmt.Errorf("reset step %s: %w", step.id, err)
		}
		marker.Done = append(marker.Done, step.id)
		if err := writeCutoverJSON(ctx, root, ResetPendingFile, marker, syncLocalDirectory); err != nil {
			return err
		}
	}
	return nil
}

type resetStep struct {
	id  string
	run func(context.Context) error
}

func planResetSteps(ctx context.Context, root, mediaDir string) ([]resetStep, error) {
	// Process originals before deleting their ownership index, including on restart.
	steps := []resetStep{{id: "studio:originals", run: func(c context.Context) error { return resetOriginals(c, root, mediaDir) }}}
	dbTargets, err := resetDatabaseTargets(ctx, root)
	if err != nil {
		return nil, err
	}
	for _, target := range dbTargets {
		t := target
		steps = append(steps, resetStep{
			id:  "db:" + t.id,
			run: func(c context.Context) error { return resetSQLiteTarget(c, t.path, t.sqlFiles) },
		})
	}
	for _, entry := range PrivacyPathInventory() {
		if entry.Path == "studio-media" || entry.Scope != ScopeHousehold || entry.Reset != ResetClear {
			continue
		}
		dir := filepath.Join(root, filepath.FromSlash(entry.Path))
		id := "dir:" + entry.Path
		steps = append(steps, resetStep{
			id:  id,
			run: func(c context.Context) error { return clearHouseholdDir(c, dir) },
		})
	}
	return steps, nil
}

type resetDBTarget struct {
	id       string
	path     string
	sqlFiles []string
}

func resetDatabaseTargets(ctx context.Context, root string) ([]resetDBTarget, error) {
	targets, err := primaryResetTargets(ctx, root)
	if err != nil {
		return nil, err
	}
	studioPath := filepath.Join(root, "studio.db")
	exists, err := pathExists(studioPath)
	if err != nil {
		return nil, err
	}
	if exists {
		targets = append(targets, resetDBTarget{id: "studio", path: studioPath, sqlFiles: []string{"sql/reset-studio.sql"}})
	}
	return targets, nil
}

func primaryResetTargets(ctx context.Context, root string) ([]resetDBTarget, error) {
	if exists, err := pathExists(filepath.Join(root, "active-layout.json")); err != nil {
		return nil, err
	} else if exists {
		layout, err := readActiveLayoutMetadata(ctx, root)
		if err != nil {
			return nil, err
		}
		return ownerResetTargets(filepath.Join(root, filepath.FromSlash(layout.Directory))), nil
	}
	if exists, err := pathExists(filepath.Join(root, "local-layout.json")); err != nil {
		return nil, err
	} else if exists {
		return ownerResetTargets(root), nil
	}
	combined := filepath.Join(root, "tenants", "default.db")
	exists, err := pathExists(combined)
	if err != nil || !exists {
		return nil, err
	}
	return []resetDBTarget{{
		id:       "combined",
		path:     combined,
		sqlFiles: []string{"sql/reset-account.sql", "sql/reset-library.sql", "sql/reset-players.sql"},
	}}, nil
}

func pathExists(path string) (bool, error) {
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	return true, nil
}

func ownerResetTargets(dir string) []resetDBTarget {
	candidates := []struct {
		name  string
		files []string
	}{
		{"account", []string{"sql/reset-account.sql"}},
		{"library", []string{"sql/reset-library.sql"}},
		{"players", []string{"sql/reset-players.sql", "sql/reset-players-owner.sql"}},
	}
	var out []resetDBTarget
	for _, item := range candidates {
		path := filepath.Join(dir, item.name+".db")
		if _, err := os.Lstat(path); err == nil {
			out = append(out, resetDBTarget{id: item.name, path: path, sqlFiles: item.files})
		}
	}
	return out
}

func resetSQLiteTarget(ctx context.Context, path string, sqlFiles []string) error {
	if _, err := regularRecoveryPath(ctx, path); err != nil {
		return err
	}
	db, err := openDatabase(ctx, path)
	if err != nil {
		return err
	}
	defer func() { _ = db.close(context.WithoutCancel(ctx)) }()
	tx, err := db.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, file := range sqlFiles {
		if _, err := tx.ExecContext(ctx, mustSQL(file)); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	_, err = db.write.ExecContext(ctx, mustSQL("sql/vacuum.sql"))
	return err
}

// clearHouseholdDir removes regular files and subdirectories under dir without ever
// following symlinks. Any symlink encountered aborts with an error.
func clearHouseholdDir(ctx context.Context, dir string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	exists, err := verifyHouseholdDir(dir)
	if err != nil || !exists {
		return err
	}
	paths, err := collectHouseholdPaths(ctx, dir)
	if err != nil {
		return err
	}
	for i := len(paths) - 1; i >= 0; i-- {
		if err := os.Remove(paths[i]); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := os.Remove(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func verifyHouseholdDir(dir string) (bool, error) {
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return false, errors.New("refusing to clear symlink or non-directory path")
	}
	return true, nil
}

func collectHouseholdPaths(ctx context.Context, dir string) ([]string, error) {
	var paths []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return errors.New("refusing to traverse symlink during reset")
		}
		if p != dir {
			paths = append(paths, p)
		}
		return nil
	})
	return paths, err
}
