package storage

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
)

// ActiveLayout is the single authority for all owner-store locations. It never
// contains credentials. Content hashes describe the frozen source, not mutable
// runtime targets; post-activation recovery must never compare/rebuild their data
// from the old credential snapshot.
type ActiveLayout struct {
	Version      int    `json:"version"`
	Kind         string `json:"kind"`
	Directory    string `json:"directory"`
	SourceSHA256 string `json:"source_sha256"`
}

func (ActiveLayout) LogValue() slog.Value { return slog.StringValue("[REDACTED]") }

// ReadActiveLayout validates metadata and target presence without opening any
// feature database. Missing or malformed state is never a combined-layout hint.
func ReadActiveLayout(ctx context.Context, root string) (ActiveLayout, error) {
	layout, err := readActiveLayoutMetadata(ctx, root)
	if err != nil {
		return ActiveLayout{}, err
	}
	for _, owner := range []string{"foundation", "account", "library", "players"} {
		if _, err := regularRecoveryPath(ctx, filepath.Join(root, filepath.FromSlash(layout.Directory), owner+".db")); err != nil {
			return ActiveLayout{}, err
		}
	}
	return layout, nil
}

// Module startup validates the authority without inspecting disabled owner files.
func readActiveLayoutMetadata(ctx context.Context, root string) (ActiveLayout, error) {
	var layout ActiveLayout
	if err := readCutoverJSON(ctx, filepath.Join(root, "active-layout.json"), &layout); err != nil {
		return ActiveLayout{}, err
	}
	if layout.Version != 1 || layout.Kind != "owners" || layout.Directory != "cutover/owners" || !validCutoverDigest(layout.SourceSHA256) {
		return ActiveLayout{}, errors.New("unsupported active layout")
	}
	if err := validateCutoverDirectory(ctx, filepath.Join(root, "cutover")); err != nil {
		return ActiveLayout{}, err
	}
	targets := filepath.Join(root, filepath.FromSlash(layout.Directory))
	if err := validateCutoverDirectory(ctx, targets); err != nil {
		return ActiveLayout{}, err
	}
	return layout, nil
}

// AbandonCutoverBeforeActivation removes only the combined startup blockade by
// moving the entire inactive cutover aside. The destination must not exist, and
// stays outside ordinary backup pruning. No data or credential is restored. The
// original combined DB has never been modified by this cutover implementation.
func AbandonCutoverBeforeActivation(ctx context.Context, root, retained string) error {
	return abandonCutover(ctx, root, retained, syncRecoveryDirectory)
}

func abandonCutover(ctx context.Context, root, retained string, syncDir recoverySync) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	retained, err = filepath.Abs(retained)
	if err != nil {
		return err
	}
	// Same-directory rename gives one durable namespace boundary. Fixed sibling
	// destination prevents moving into the tree being moved or outside DATA_DIR.
	if filepath.Dir(retained) != root || filepath.Base(retained) == "cutover" {
		return errors.New("retained cutover must be a new sibling inside the data directory")
	}
	if err := requireNoActiveLayout(ctx, root); err != nil {
		return err
	}
	if _, err := os.Lstat(retained); !errors.Is(err, os.ErrNotExist) {
		return errors.Join(err, errors.New("retained cutover destination already exists"))
	}
	if err := validateCutoverDirectory(ctx, filepath.Join(root, "cutover")); err != nil {
		return err
	}
	if err := syncDir(ctx, root); err != nil {
		return err
	}
	// A crash before manifest rename may leave an unpublished temporary file.
	// No runtime can have used it; retain its target set with the rest of cutover.
	temporary := filepath.Join(root, "active-layout.json.tmp")
	if _, err := regularRecoveryPath(ctx, temporary); err == nil {
		if err := os.Remove(temporary); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(filepath.Join(root, "cutover"), retained); err != nil {
		return err
	}
	return syncDir(ctx, root)
}
