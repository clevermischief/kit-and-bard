package storage

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
)

// CutoverRequest requires exclusive offline ownership of an existing installation.
// The master key is retained in place; no provider request or key creation occurs.
type CutoverRequest struct {
	DataDir       string
	MasterKeyFile string
}

func (CutoverRequest) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// CutoverCheckpoint binds the original recovery snapshot and upgraded copy to
// one inactive target set. The active-layout manifest alone authorizes runtime.
type CutoverCheckpoint struct {
	Version               int    `json:"version"`
	State                 string `json:"state"`
	OriginalSchema        int    `json:"original_schema"`
	OriginalSHA256        string `json:"original_sha256"`
	SourceSHA256          string `json:"source_sha256"`
	KeySHA256             string `json:"key_sha256"`
	RestoreRequiresSignIn bool   `json:"restore_requires_sign_in"`
}

func (CutoverCheckpoint) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// FreezeCombinedStore pins a consistent original snapshot before upgrading only
// a disposable working copy. Once capture is committed, retries never read the
// combined database again. Normal combined startup is blocked by cutover/.
func FreezeCombinedStore(ctx context.Context, request CutoverRequest) (CutoverCheckpoint, error) {
	return freezeCombinedStore(ctx, request, syncRecoveryDirectory)
}

func freezeCombinedStore(ctx context.Context, request CutoverRequest, syncDir recoverySync) (CutoverCheckpoint, error) {
	request, err := cutoverPaths(ctx, request)
	if err != nil {
		return CutoverCheckpoint{}, err
	}
	if err := syncDir(ctx, request.DataDir); err != nil {
		return CutoverCheckpoint{}, err
	}
	if err := requireNoActiveLayout(ctx, request.DataDir); err != nil {
		return CutoverCheckpoint{}, err
	}
	if err := requireCutoverInputLayout(ctx, request.DataDir); err != nil {
		return CutoverCheckpoint{}, err
	}
	root := filepath.Join(request.DataDir, "cutover")
	if err := makeCutoverDirectory(ctx, root, syncDir); err != nil {
		return CutoverCheckpoint{}, err
	}
	report, err := startCutover(ctx, root, request.MasterKeyFile, syncDir)
	if err != nil {
		return CutoverCheckpoint{}, err
	}
	if report.State == "capturing" {
		report, err = captureCombinedSource(ctx, request, report, syncDir)
		if err != nil {
			return CutoverCheckpoint{}, err
		}
	}
	if err := verifyOriginalSnapshot(ctx, root, report); err != nil {
		return CutoverCheckpoint{}, err
	}
	if report.State == "captured" {
		report, err = upgradeCapturedSource(ctx, root, report, syncDir)
		if err != nil {
			return CutoverCheckpoint{}, err
		}
	}
	if err := verifyCutoverSource(ctx, request, report); err != nil {
		return CutoverCheckpoint{}, err
	}
	return report, nil
}

// ActivateOwnerStores freezes, copies and verifies before publishing one durable
// layout manifest. Repetition after activation never reopens or recopies targets:
// their vault may already have consumed a refresh token.
func ActivateOwnerStores(ctx context.Context, request CutoverRequest) (ActiveLayout, error) {
	return activateOwnerStores(ctx, request, syncRecoveryDirectory)
}

func activateOwnerStores(ctx context.Context, request CutoverRequest, syncDir recoverySync) (ActiveLayout, error) {
	request, err := cutoverPaths(ctx, request)
	if err != nil {
		return ActiveLayout{}, err
	}
	if err := syncDir(ctx, request.DataDir); err != nil {
		return ActiveLayout{}, err
	}
	if _, err := os.Lstat(filepath.Join(request.DataDir, "active-layout.json")); err == nil {
		layout, err := ReadActiveLayout(ctx, request.DataDir)
		if err != nil {
			return ActiveLayout{}, err
		}
		return layout, syncDir(ctx, request.DataDir)
	} else if !errors.Is(err, os.ErrNotExist) {
		return ActiveLayout{}, err
	}
	report, err := freezeCombinedStore(ctx, request, syncDir)
	if err != nil {
		return ActiveLayout{}, err
	}
	root := filepath.Join(request.DataDir, "cutover")
	targets := filepath.Join(root, "owners")
	if err := makeCutoverDirectory(ctx, targets, syncDir); err != nil {
		return ActiveLayout{}, err
	}
	if _, err := PrepareOwnerStores(ctx, filepath.Join(root, "source.db"), targets); err != nil {
		return ActiveLayout{}, err
	}
	if err := syncPreparedTargets(ctx, targets, syncDir); err != nil {
		return ActiveLayout{}, err
	}
	if err := verifyCutoverSource(ctx, request, report); err != nil {
		return ActiveLayout{}, err
	}
	report.State = "verified"
	if err := writeCutoverJSON(ctx, root, "checkpoint.json", report, syncDir); err != nil {
		return ActiveLayout{}, err
	}
	layout := ActiveLayout{Version: 1, Kind: "owners", Directory: "cutover/owners", SourceSHA256: report.SourceSHA256}
	if err := writeCutoverJSON(ctx, request.DataDir, "active-layout.json", layout, syncDir); err != nil {
		return ActiveLayout{}, err
	}
	return layout, nil
}

func requireNoActiveLayout(ctx context.Context, root string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, err := os.Lstat(filepath.Join(root, "active-layout.json"))
	if !errors.Is(err, os.ErrNotExist) {
		return errors.Join(err, errors.New("active layout must never be frozen or recopied"))
	}
	return nil
}
