package storage

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

// RecoverySet retains the pre-cutover database, key, optional catalog and private
// filesystem state. It is not a portable export or a post-cutover backup.
type RecoverySet struct {
	Version     int               `json:"version"`
	State       string            `json:"state"`
	Checkpoint  CutoverCheckpoint `json:"checkpoint"`
	Files       []recoverySetFile `json:"files"`
	Directories []string          `json:"directories"`
}

type recoverySetFile struct {
	Path   string `json:"path"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

func (RecoverySet) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// PrepareRecoverySet requires offline exclusive ownership. Publication resumes
// from its inventory; completed pinned sets are verified, never rebuilt.
func PrepareRecoverySet(ctx context.Context, request CutoverRequest) (RecoverySet, error) {
	return prepareRecoverySet(ctx, request, syncRecoveryDirectory)
}

func prepareRecoverySet(ctx context.Context, request CutoverRequest, syncDir recoverySync) (RecoverySet, error) {
	report, err := freezeCombinedStore(ctx, request, syncDir)
	if err != nil {
		return RecoverySet{}, err
	}
	root := filepath.Join(request.DataDir, "cutover", "recovery-set")
	if err := makeCutoverDirectory(ctx, root, syncDir); err != nil {
		return RecoverySet{}, err
	}
	set, err := readRecoverySet(ctx, root)
	if errors.Is(err, os.ErrNotExist) {
		set, err = startRecoverySet(ctx, request, report, syncDir)
	}
	if err != nil {
		return RecoverySet{}, err
	}
	report.State = "frozen"
	if set.Checkpoint != report {
		return RecoverySet{}, errors.New("recovery inventory differs from frozen cutover")
	}
	if err := verifyRecoverySetInputs(ctx, request, set); err != nil {
		return RecoverySet{}, err
	}
	if set.State == "pinned" {
		verified, err := VerifyRecoverySet(ctx, root)
		if err != nil {
			return RecoverySet{}, err
		}
		return verified, syncDir(ctx, root)
	}
	if err := copyRecoverySet(ctx, request, set, syncDir); err != nil {
		return RecoverySet{}, err
	}
	if err := writeCutoverJSON(ctx, root, "checkpoint.json", set.Checkpoint, syncDir); err != nil {
		return RecoverySet{}, err
	}
	if err := verifyRecoverySetFiles(ctx, root, set); err != nil {
		return RecoverySet{}, err
	}
	set.State = "pinned"
	if err := writeCutoverJSON(ctx, root, "recovery-set.json", set, syncDir); err != nil {
		return RecoverySet{}, err
	}
	return VerifyRecoverySet(ctx, root)
}

// ActivateRecoverableStores gates activation on a complete verified recovery set.
// Activated retries validate the retained set and never recopy active credentials.
func ActivateRecoverableStores(ctx context.Context, request CutoverRequest) (ActiveLayout, error) {
	return activateRecoverableStores(ctx, request, syncRecoveryDirectory)
}

func activateRecoverableStores(ctx context.Context, request CutoverRequest, syncDir recoverySync) (ActiveLayout, error) {
	if err := requireCutoverInputLayout(ctx, request.DataDir); err != nil {
		return ActiveLayout{}, err
	}
	if err := syncDir(ctx, request.DataDir); err != nil {
		return ActiveLayout{}, err
	}
	set, err := recoverySetForActivation(ctx, request, syncDir)
	if err != nil {
		return ActiveLayout{}, err
	}
	binding, err := recoveryKeyBinding(ctx, request.MasterKeyFile)
	if err != nil {
		return ActiveLayout{}, err
	}
	if binding != set.Checkpoint.KeySHA256 {
		return ActiveLayout{}, errors.New("retained recovery key differs from installation key")
	}
	layout, err := activateOwnerStores(ctx, request, syncDir)
	if err != nil {
		return ActiveLayout{}, err
	}
	if layout.SourceSHA256 != set.Checkpoint.SourceSHA256 {
		return ActiveLayout{}, errors.New("active layout differs from recovery source")
	}
	return layout, nil
}

// VerifyRecoverySet needs no live installation. The private set may be copied to
// offline backup storage and verified there without replaying a provider grant.
func VerifyRecoverySet(ctx context.Context, root string) (RecoverySet, error) {
	if err := validateCutoverDirectory(ctx, root); err != nil {
		return RecoverySet{}, err
	}
	set, err := readRecoverySet(ctx, root)
	if err != nil {
		return RecoverySet{}, err
	}
	if set.State != "pinned" {
		return RecoverySet{}, errors.New("recovery set is incomplete")
	}
	if err := verifyRecoverySetFiles(ctx, root, set); err != nil {
		return RecoverySet{}, err
	}
	return set, nil
}

// RestoreRecoverySet creates a new combined installation and invalidates the old
// grant before publishing it. It never modifies active owners or the recovery set.
func RestoreRecoverySet(ctx context.Context, root, destination string) error {
	return restoreRecoverySet(ctx, root, destination, syncRecoveryDirectory)
}

func restoreRecoverySet(ctx context.Context, root, destination string, syncDir recoverySync) error {
	var err error
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	destination, err = recoverySetDestination(root, destination)
	if err != nil {
		return err
	}

	set, err := VerifyRecoverySet(ctx, root)
	if err != nil {
		return err
	}
	request := CombinedRecoveryRequest{CutoverDir: root, MasterKeyFile: filepath.Join(root, "master.key"), Destination: destination}
	return restoreCombinedWithFiles(ctx, request, syncDir, func(ctx context.Context, target string) error {
		if err := copyRecoverySetToDestination(ctx, root, target, set, syncDir); err != nil {
			return err
		}
		// Verify again before releasing the startup blockade, including the source DB.
		_, err := VerifyRecoverySet(ctx, root)
		return err
	})
}

func recoverySetDestination(root, destination string) (string, error) {
	if destination == "" {
		return "", errors.New("new recovery destination is required")
	}
	absolute, err := filepath.Abs(destination)
	if err != nil {
		return "", err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(absolute))
	if err != nil {
		return "", err
	}
	absolute = filepath.Join(parent, filepath.Base(absolute))
	root, err = filepath.Abs(root)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, absolute)
	if err != nil || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		return "", errors.New("recovery destination must be outside the retained set")
	}
	return absolute, nil
}

func recoverySetForActivation(ctx context.Context, request CutoverRequest, syncDir recoverySync) (RecoverySet, error) {
	_, err := os.Lstat(filepath.Join(request.DataDir, "active-layout.json"))
	if err == nil {
		return VerifyRecoverySet(ctx, filepath.Join(request.DataDir, "cutover", "recovery-set"))
	}
	if !errors.Is(err, os.ErrNotExist) {
		return RecoverySet{}, err
	}
	return prepareRecoverySet(ctx, request, syncDir)
}
