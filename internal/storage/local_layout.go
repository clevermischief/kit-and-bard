package storage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"kitandbard/internal/modules"
)

var ErrModuleUpgrade = errors.New("combined installation requires an explicit offline owner-store upgrade before Studio-only startup")

// Fresh independent installations track initialized owners, not enabled modules.
// A deployment flag never deletes data. Pending owners are adopted unchanged if
// their schema/seed transaction completed before interruption.
type localLayout struct {
	Version int               `json:"version"`
	Owners  map[string]string `json:"owners"`
}

func needsLocalLayout(ctx context.Context, root string, enabled modules.Selection) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if _, err := os.Lstat(filepath.Join(root, "local-layout.json")); err == nil {
		return true, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if enabled.Players() {
		return false, nil
	}
	for _, name := range []string{"catalog.db", "tenants"} {
		if _, err := os.Lstat(filepath.Join(root, name)); !errors.Is(err, os.ErrNotExist) {
			return false, errors.Join(err, ErrModuleUpgrade)
		}
	}
	if err := requireCombinedLayout(ctx, root); err != nil {
		return false, err
	}
	return true, nil
}

func readLocalLayout(ctx context.Context, root string) (localLayout, error) {
	var layout localLayout
	err := readCutoverJSON(ctx, filepath.Join(root, "local-layout.json"), &layout)
	if errors.Is(err, os.ErrNotExist) {
		return localLayout{Version: 1, Owners: make(map[string]string)}, nil
	}
	if err != nil {
		return localLayout{}, err
	}
	if layout.Version != 1 || layout.Owners == nil {
		return localLayout{}, errors.New("invalid local layout")
	}
	for owner, state := range layout.Owners {
		if (owner != "foundation" && owner != "account" && owner != "library" && owner != "players") || (state != "initializing" && state != "ready") {
			return localLayout{}, errors.New("unsupported local owner inventory")
		}
	}
	return layout, nil
}

func syncLocalDirectory(ctx context.Context, root string) error {
	if runtime.GOOS == "linux" {
		return syncRecoveryDirectory(ctx, root)
	}
	// Native development retains file-sync/atomic-rename behavior. Cutover APIs
	// still refuse unsupported directory durability; this never copies a grant.
	return ctx.Err()
}

func openLocalRuntime(ctx context.Context, root string, enabled modules.Selection) (*Runtime, error) {
	for _, name := range []string{"active-layout.json.tmp", "cutover", "catalog.db", "tenants", "restore-in-progress", "restore-in-progress.tmp", "preparation.json", "recovery.json"} {
		if _, err := os.Lstat(filepath.Join(root, name)); !errors.Is(err, os.ErrNotExist) {
			return nil, errors.Join(err, errors.New("conflicting local layout artifacts"))
		}
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}
	layout, err := readLocalLayout(ctx, root)
	if err != nil {
		return nil, err
	}
	r := &Runtime{local: true}
	for _, item := range []struct {
		owner  string
		target **Store
	}{
		{"foundation", &r.Foundation}, {"library", &r.Library}, {"account", &r.Account}, {"players", &r.Players},
	} {
		if !enabled.Players() && item.owner == "players" { // Studio holds its own grant in the account store
			continue
		}
		db, err := openLocalOwner(ctx, root, item.owner, layout)
		if err != nil {
			return nil, errors.Join(err, r.Close(context.WithoutCancel(ctx)))
		}
		*item.target = &Store{tenant: db, owner: item.owner, libraryGate: make(chan struct{}, 1), librarySyncGate: make(chan struct{}, 1)}
	}
	if err := r.configureInitialKey(ctx); err != nil {
		return nil, errors.Join(err, r.Close(context.WithoutCancel(ctx)))
	}
	return r, nil
}

func openLocalOwner(ctx context.Context, root, owner string, layout localLayout) (*database, error) {
	state := layout.Owners[owner]
	path := filepath.Join(root, owner+".db")
	if err := prepareLocalOwner(ctx, root, owner, layout); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(path); err == nil {
		if _, err := regularRecoveryPath(ctx, path); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	db, err := openDatabase(ctx, path)
	if err != nil {
		return nil, err
	}
	err = initializeLocalOwner(ctx, db, owner, state != "ready")
	if err == nil {
		err = upgradeRuntimeOwner(ctx, db, owner, root)
	}
	if err == nil {
		err = validateRuntimeOwner(ctx, db, owner)
	}
	if err == nil && state != "ready" {
		layout.Owners[owner] = "ready"
		err = writeCutoverJSON(ctx, root, "local-layout.json", layout, syncLocalDirectory)
	}
	if err != nil {
		return nil, errors.Join(err, db.close(context.WithoutCancel(ctx)))
	}
	return db, nil
}

func prepareLocalOwner(ctx context.Context, root, owner string, layout localLayout) error {
	path := filepath.Join(root, owner+".db")
	state := layout.Owners[owner]
	if state == "ready" {
		_, err := regularRecoveryPath(ctx, path)
		return err
	}
	if state == "initializing" {
		return nil
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return errors.Join(err, errors.New("unlisted owner file must not be adopted"))
	}
	layout.Owners[owner] = "initializing"
	return writeCutoverJSON(ctx, root, "local-layout.json", layout, syncLocalDirectory)
}

func (r *Runtime) configureInitialKey(ctx context.Context) error {
	if r.Account == nil {
		return nil
	}
	r.allowInitialKey = true
	for _, grant := range []int64{GrantPlayers, GrantStudio} { // One key seals both grants.
		record, err := r.Account.Grant(grant).Account(ctx)
		if err != nil {
			return err
		}
		r.allowInitialKey = r.allowInitialKey && record.Status == "not_linked" && record.ClientID == "" && len(record.RefreshCipher) == 0
	}
	return nil
}
