package storage

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"kitandbard/internal/instanceexport"
	"kitandbard/internal/modules"
)

// Runtime owns persistence lifetimes. Only the composition root receives this
// manager; services receive their existing consumer-owned capability interfaces.
// Owner handles borrow pools and must not be closed independently.
type Runtime struct {
	Foundation, Account, Library, Players *Store
	Studio                                *Store // studio.db in every layout, when Studio is enabled
	combined                              *Store
	local                                 bool
	allowInitialKey                       bool
	root                                  string
}

// OpenRuntime selects the authoritative manifest when present. It never performs
// cutover or creates missing active targets. Existing and fresh combined roots
// retain their layout until an explicit offline upgrade is performed.
func OpenRuntime(ctx context.Context, root string) (*Runtime, error) {
	return OpenRuntimeModules(ctx, root, modules.Both)
}

// SetLogger attaches a structured logger to every active store handle in the
// runtime so storage failures carry the caller's request_id when present on ctx.
func (r *Runtime) SetLogger(logger *slog.Logger) {
	if r == nil {
		return
	}
	for _, store := range []*Store{r.Foundation, r.Account, r.Library, r.Players, r.Studio, r.combined} {
		store.SetLogger(logger)
	}
}

func OpenRuntimeModules(ctx context.Context, root string, enabled modules.Selection) (*Runtime, error) {
	r, err := openLayoutRuntime(ctx, root, enabled)
	if err != nil || !enabled.Studio() {
		return r, err
	}
	if r.Studio, err = openStudioOwner(ctx, r.root); err != nil {
		return nil, errors.Join(err, r.Close(context.WithoutCancel(ctx)))
	}
	if err := r.keepKeyForConnectedServices(ctx); err != nil {
		return nil, errors.Join(err, r.Close(context.WithoutCancel(ctx)))
	}
	return r, nil
}

func openLayoutRuntime(ctx context.Context, root string, enabled modules.Selection) (*Runtime, error) {
	if !enabled.Valid() {
		return nil, errors.New("invalid module selection")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if root == "" {
		return nil, errors.New("storage directory is required")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	var r *Runtime
	if _, err := os.Lstat(filepath.Join(root, "active-layout.json")); errors.Is(err, os.ErrNotExist) {
		r, err = openUnactivatedRuntime(ctx, root, enabled)
		if err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	} else if r, err = openActivatedRuntime(ctx, root, enabled); err != nil {
		return nil, err
	}
	r.root = root
	return r, nil
}

func openUnactivatedRuntime(ctx context.Context, root string, enabled modules.Selection) (*Runtime, error) {
	useLocal, err := needsLocalLayout(ctx, root, enabled)
	if err != nil {
		return nil, err
	}
	if useLocal {
		return openLocalRuntime(ctx, root, enabled)
	}
	combined, err := Open(ctx, root)
	if err != nil {
		return nil, err
	}
	return &Runtime{Foundation: combined, Account: combined, Library: combined, Players: combined, combined: combined}, nil
}

func openActivatedRuntime(ctx context.Context, root string, enabled modules.Selection) (*Runtime, error) {
	if _, err := os.Lstat(filepath.Join(root, "local-layout.json")); !errors.Is(err, os.ErrNotExist) {
		return nil, errors.Join(err, errors.New("conflicting layout authorities"))
	}
	layout, err := readActiveLayoutMetadata(ctx, root)
	if err != nil {
		return nil, err
	}
	runtime := &Runtime{}
	for _, item := range []struct {
		owner  string
		target **Store
	}{
		{"foundation", &runtime.Foundation}, {"account", &runtime.Account}, {"library", &runtime.Library}, {"players", &runtime.Players},
	} {
		if !enabled.Players() && item.owner == "players" { // Studio holds its own grant in the account store
			continue
		}
		db, err := openRuntimeOwner(ctx, root, layout.Directory, item.owner)
		if err != nil {
			return nil, errors.Join(err, runtime.Close(context.WithoutCancel(ctx)))
		}
		*item.target = &Store{tenant: db, owner: item.owner, libraryGate: make(chan struct{}, 1), librarySyncGate: make(chan struct{}, 1)}
	}
	if err := runtime.configureRestoredKey(ctx, root); err != nil {
		return nil, errors.Join(err, runtime.Close(context.WithoutCancel(ctx)))
	}
	return runtime, nil
}

// configureRestoredKey lets an activated installation create a new master key only when it
// was restored from a plain backup (its marker file is present) and nothing is sealed with
// the old key: neither grant holds a secret and no alert channel keeps an address or token.
// Connected services are checked once Studio's store is open. Without the marker a missing key still stops startup, so a key file that failed to
// mount is never silently replaced.
func (r *Runtime) configureRestoredKey(ctx context.Context, root string) error {
	if info, err := os.Lstat(filepath.Join(root, RestoreMarker)); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	if err := r.configureInitialKey(ctx); err != nil || !r.allowInitialKey || r.Players == nil {
		return err
	}
	var sealed int64
	if err := r.Players.tenant.read.QueryRowContext(ctx, mustSQL("sql/sealed-alerts.sql")).Scan(&sealed); err != nil {
		return err
	}
	r.allowInitialKey = sealed == 0
	return nil
}

// keepKeyForConnectedServices withdraws the leave to create a new master key while a connected
// service still holds an address and key sealed with the old one. Studio's store opens
// after the layout's own, so this runs once it has. A plain backup clears those secrets,
// so a restored one is not stopped by it.
func (r *Runtime) keepKeyForConnectedServices(ctx context.Context) error {
	if !r.allowInitialKey || r.Studio == nil {
		return nil
	}
	var sealed int64
	if err := r.Studio.tenant.read.QueryRowContext(ctx, mustSQL("sql/sealed-services.sql")).Scan(&sealed); err != nil {
		return err
	}
	r.allowInitialKey = sealed == 0
	return nil
}

func openRuntimeOwner(ctx context.Context, root, directory, owner string) (*database, error) {
	path := filepath.Join(root, filepath.FromSlash(directory), owner+".db")
	if _, err := regularRecoveryPath(ctx, path); err != nil {
		return nil, err
	}
	db, err := openDatabase(ctx, path)
	if err != nil {
		return nil, err
	}
	err = upgradeRuntimeOwner(ctx, db, owner, root)
	if err == nil {
		err = validateRuntimeOwner(ctx, db, owner)
	}
	if err != nil {
		return nil, errors.Join(fmt.Errorf("invalid %s store: %w", owner, err), db.close(context.WithoutCancel(ctx)))
	}
	return db, nil
}

// Check probes exactly the constructed databases and never reaches the provider.
func (r *Runtime) Check(ctx context.Context) error {
	if r.Studio != nil {
		if err := r.Studio.Check(ctx); err != nil {
			return err
		}
	}
	if r.combined != nil {
		return r.combined.Check(ctx)
	}
	for _, store := range []*Store{r.Foundation, r.Account, r.Library, r.Players} {
		if store != nil {
			if err := store.Check(ctx); err != nil {
				return err
			}
		}
	}
	return nil
}

// Close runs after request/worker draining, checkpointing every constructed pool
// even if an earlier owner fails. Combined aliases close only once.
func (r *Runtime) Close(ctx context.Context) error {
	var result error
	if r.Studio != nil {
		result = r.Studio.Close(ctx)
	}
	if r.combined != nil {
		return errors.Join(result, r.combined.Close(ctx))
	}
	for _, store := range []*Store{r.Players, r.Library, r.Account, r.Foundation} {
		if store != nil {
			result = errors.Join(result, store.Close(ctx))
		}
	}
	return result
}

func (r *Runtime) Exports() instanceexport.Source {
	if r.combined != nil {
		return r.combined
	}
	result := ownerExports{library: r.Library.tenant.read}
	if r.Players != nil {
		result.players = r.Players.tenant.read
	}
	return result
}

func (r *Runtime) PlayerLibrary() *PlayerLibrary {
	return &PlayerLibrary{library: r.Library, players: r.Players}
}

// Separated tells composition that an activated installation must retain its original
// key while anything is sealed with it, even when its grant requires sign-in.
func (r *Runtime) Separated() bool { return r.combined == nil }

func (r *Runtime) RequiresExistingKey() bool { return r.Separated() && !r.allowInitialKey }

// SchemaVersion records one open SQLite store's PRAGMA user_version for support diagnostics.
type SchemaVersion struct {
	Store   string
	Version int
}

// SchemaVersions reports the active storage layout and each open store's schema version.
func (r *Runtime) SchemaVersions(ctx context.Context) (string, []SchemaVersion, error) {
	if r == nil {
		return "unknown", nil, errors.New("storage runtime unavailable")
	}
	type entry struct {
		name  string
		store *Store
	}
	layout := "owners"
	var entries []entry
	if r.combined != nil {
		layout = "combined"
		entries = []entry{{"combined", r.combined}, {"studio", r.Studio}}
	} else {
		if r.local {
			layout = "local"
		}
		entries = []entry{
			{"foundation", r.Foundation},
			{"account", r.Account},
			{"library", r.Library},
			{"players", r.Players},
			{"studio", r.Studio},
		}
	}
	versions := make([]SchemaVersion, 0, len(entries))
	for _, item := range entries {
		if item.store == nil || item.store.tenant == nil {
			continue
		}
		var v int
		if err := item.store.tenant.read.QueryRowContext(ctx, mustSQL("sql/version.sql")).Scan(&v); err != nil {
			return layout, nil, err
		}
		versions = append(versions, SchemaVersion{Store: item.name, Version: v})
	}
	return layout, versions, nil
}
