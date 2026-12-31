package storage

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"

	"kitandbard/internal/storage/tenantdb"
)

// CombinedRecoveryRequest restores only the pinned database to a new data
// directory. It never replaces active owner stores or restores a usable old
// provider grant. Keep the existing key and other private files separately.
type CombinedRecoveryRequest struct {
	CutoverDir    string
	MasterKeyFile string
	Destination   string
}

func (CombinedRecoveryRequest) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// RestoreCombinedRecovery is an offline rollback escape hatch. The destination
// must not exist. Failure leaves private material for inspection; any incomplete
// destination containing a credential is blocked from normal combined startup.
// Retry into another new directory after inspecting the failed destination.
func RestoreCombinedRecovery(ctx context.Context, request CombinedRecoveryRequest) error {
	return restoreCombinedRecovery(ctx, request, syncRecoveryDirectory)
}

func restoreCombinedRecovery(ctx context.Context, request CombinedRecoveryRequest, syncDir recoverySync) error {
	return restoreCombinedWithFiles(ctx, request, syncDir, nil)
}

func restoreCombinedWithFiles(ctx context.Context, request CombinedRecoveryRequest, syncDir recoverySync, finish func(context.Context, string) error) error {
	report, err := validateCombinedRecovery(ctx, request)
	if err != nil {
		return err
	}
	if err := syncDir(ctx, filepath.Dir(request.Destination)); err != nil {
		return err
	}
	if err := os.Mkdir(request.Destination, 0o700); err != nil {
		return err
	}
	if err := syncDir(ctx, filepath.Dir(request.Destination)); err != nil {
		return err
	}
	// No database is created until this blockade is durable.
	if err := writeCutoverJSON(ctx, request.Destination, "restore-in-progress", report, syncDir); err != nil {
		return err
	}
	tenants := filepath.Join(request.Destination, "tenants")
	if err := makeCutoverDirectory(ctx, tenants, syncDir); err != nil {
		return err
	}
	if err := restoreSanitizedDatabase(ctx, request, report, syncDir); err != nil {
		return err
	}
	if finish != nil {
		if err := finish(ctx, request.Destination); err != nil {
			return err
		}
	}
	if err := os.Remove(filepath.Join(request.Destination, "restore-in-progress")); err != nil {
		return err
	}
	return syncDir(ctx, request.Destination)
}

func validateCombinedRecovery(ctx context.Context, request CombinedRecoveryRequest) (CutoverCheckpoint, error) {
	if request.Destination == "" {
		return CutoverCheckpoint{}, errors.New("new recovery destination is required")
	}
	if err := validateCutoverDirectory(ctx, request.CutoverDir); err != nil {
		return CutoverCheckpoint{}, err
	}
	var report CutoverCheckpoint
	if err := readCutoverJSON(ctx, filepath.Join(request.CutoverDir, "checkpoint.json"), &report); err != nil {
		return CutoverCheckpoint{}, err
	}
	if !validCutoverCheckpoint(report) || report.State == "capturing" {
		return CutoverCheckpoint{}, errors.New("original recovery snapshot is not pinned")
	}
	binding, err := recoveryKeyBinding(ctx, request.MasterKeyFile)
	if err != nil {
		return CutoverCheckpoint{}, err
	}
	if binding != report.KeySHA256 {
		return CutoverCheckpoint{}, errors.New("recovery master key binding differs")
	}
	if err := verifyOriginalSnapshot(ctx, request.CutoverDir, report); err != nil {
		return CutoverCheckpoint{}, err
	}
	return report, nil
}

func restoreSanitizedDatabase(ctx context.Context, request CombinedRecoveryRequest, report CutoverCheckpoint, syncDir recoverySync) error {
	source, err := openCutoverSource(ctx, filepath.Join(request.CutoverDir, "original.db"), true)
	if err != nil {
		return err
	}
	path := filepath.Join(request.Destination, "tenants", "default.db")
	err = vacuumCutoverSnapshot(ctx, source, path, syncDir)
	if err := errors.Join(err, source.Close()); err != nil {
		return err
	}
	if report.OriginalSchema >= 2 {
		if err := invalidateRestoredGrant(ctx, path); err != nil {
			return err
		}
	}
	if err := syncCutoverFile(ctx, path); err != nil {
		return err
	}
	return syncDir(ctx, filepath.Dir(path))
}

func invalidateRestoredGrant(ctx context.Context, path string) error {
	db, err := openDatabase(ctx, path)
	if err != nil {
		return err
	}
	err = clearRestoredGrant(ctx, db)
	return errors.Join(err, db.close(context.WithoutCancel(ctx)))
}

func clearRestoredGrant(ctx context.Context, db *database) error {
	if _, err := db.write.ExecContext(ctx, mustSQL("sql/sync-full.sql")); err != nil {
		return err
	}
	tx, err := db.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := tenantdb.New(tx).RequireEverySignIn(ctx); err != nil {
		return err
	}
	return tx.Commit()
}
