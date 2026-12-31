package storage

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
)

var ErrRecoveryDurability = errors.New("durable recovery snapshots are supported only on Linux local filesystems")

// RecoveryRequest refers to an already frozen current-schema VACUUM snapshot and the
// existing master key. The caller owns exclusive offline access. No live source,
// key creation, schema upgrade or account request is performed by this API.
type RecoveryRequest struct {
	SnapshotPath  string
	MasterKeyFile string
	RecoveryDir   string
}

func (RecoveryRequest) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// RecoveryPin is private recovery evidence, never an active-layout manifest.
// The key is retained separately; its digest binds this pin to the supplied key,
// without claiming that the supplied key has decrypted the source credential.
type RecoveryPin struct {
	Version               int    `json:"version"`
	SourceSchema          int    `json:"source_schema"`
	SourceSHA256          string `json:"source_sha256"`
	KeySHA256             string `json:"key_sha256"`
	State                 string `json:"state"`
	RestoreRequiresSignIn bool   `json:"restore_requires_sign_in"`
}

func (RecoveryPin) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

type recoverySync func(context.Context, string) error

// PinRecoverySnapshot preserves a verified byte-for-byte source outside ordinary
// pre-migration pruning. It has no CLI/startup caller and never activates stores.
// The recovery directory's parent must already exist on the local filesystem.
func PinRecoverySnapshot(ctx context.Context, request RecoveryRequest) (RecoveryPin, error) {
	return pinRecoverySnapshot(ctx, request, syncRecoveryDirectory)
}

func pinRecoverySnapshot(ctx context.Context, request RecoveryRequest, syncDir recoverySync) (RecoveryPin, error) {
	request, err := recoveryPaths(ctx, request)
	if err != nil {
		return RecoveryPin{}, err
	}
	// Probe support before creating any recovery state. Also flush the parent of
	// a previously created root when resuming after an uncertain directory sync.
	if err := syncDir(ctx, filepath.Dir(request.RecoveryDir)); err != nil {
		return RecoveryPin{}, err
	}
	want, err := recoveryEvidence(ctx, request)
	if err != nil {
		return RecoveryPin{}, err
	}
	if err := createRecoveryDirectory(ctx, request.RecoveryDir, syncDir); err != nil {
		return RecoveryPin{}, err
	}
	report, err := startRecoveryPin(ctx, request.RecoveryDir, want, syncDir)
	if err != nil {
		return RecoveryPin{}, err
	}
	if report.State == "pinning" {
		if err := copyRecoverySnapshot(ctx, request, syncDir); err != nil {
			return RecoveryPin{}, err
		}
	}
	if err := verifyRecoveryEvidence(ctx, request.RecoveryDir, request.MasterKeyFile, report); err != nil {
		return RecoveryPin{}, err
	}
	if err := matchPreparationSource(ctx, request.SnapshotPath, report.SourceSHA256); err != nil {
		return RecoveryPin{}, err
	}
	report.State = "pinned"
	if err := saveRecoveryPin(ctx, request.RecoveryDir, report, syncDir); err != nil {
		return RecoveryPin{}, err
	}
	return report, nil
}

// VerifyRecoverySnapshot works without the original snapshot. It rechecks the
// retained database and key binding, and does not restore or run a token vault.
func VerifyRecoverySnapshot(ctx context.Context, root, keyFile string) (RecoveryPin, error) {
	if err := validateRecoveryDirectory(ctx, root); err != nil {
		return RecoveryPin{}, err
	}
	report, err := readRecoveryPin(ctx, root)
	if err != nil || report.State != "pinned" {
		return RecoveryPin{}, errors.Join(err, errors.New("recovery snapshot is not pinned"))
	}
	if err := verifyRecoveryEvidence(ctx, root, keyFile, report); err != nil {
		return RecoveryPin{}, err
	}
	return report, nil
}

func createRecoveryDirectory(ctx context.Context, root string, syncDir recoverySync) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Mkdir(root, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if err := syncDir(ctx, filepath.Dir(root)); err != nil {
		return err
	}
	return validateRecoveryDirectory(ctx, root)
}

func recoveryEvidence(ctx context.Context, request RecoveryRequest) (RecoveryPin, error) {
	if err := validateSnapshotFile(ctx, request.SnapshotPath); err != nil {
		return RecoveryPin{}, err
	}
	db, err := openFrozenSnapshot(ctx, request.SnapshotPath)
	if err != nil {
		return RecoveryPin{}, err
	}
	if err := errors.Join(checkPreparedIntegrity(ctx, db), db.Close()); err != nil {
		return RecoveryPin{}, err
	}
	source, err := fingerprintSnapshot(ctx, request.SnapshotPath)
	if err != nil {
		return RecoveryPin{}, err
	}
	key, err := recoveryKeyBinding(ctx, request.MasterKeyFile)
	if err != nil {
		return RecoveryPin{}, err
	}
	return RecoveryPin{Version: 1, SourceSchema: declaredSchema("tenant"), SourceSHA256: source, KeySHA256: key, State: "pinning", RestoreRequiresSignIn: true}, nil
}

func verifyRecoveryEvidence(ctx context.Context, root, keyFile string, report RecoveryPin) error {
	got, err := recoveryEvidence(ctx, RecoveryRequest{SnapshotPath: filepath.Join(root, "household.db"), MasterKeyFile: keyFile})
	if err != nil {
		return err
	}
	got.State = report.State
	if got != report {
		return errors.New("recovery evidence does not match retained snapshot and key binding")
	}
	return nil
}
