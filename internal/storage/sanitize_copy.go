package storage

import (
	"context"
	"errors"

	"kitandbard/internal/modules"
)

// SanitizeCopy is only for a stopped, locked copy before normal startup. No
// provider client is constructed. Retain the key and service credentials.
func SanitizeCopy(ctx context.Context, dir string, enabled modules.Selection) error {
	targets, err := primaryResetTargets(ctx, dir)
	if err != nil {
		return err
	}
	found := false
	for _, target := range targets {
		if target.id == "combined" || target.id == "account" {
			found = true
		}
	}
	if !found {
		return errors.New("no account database in restore copy")
	}
	r, err := openLayoutRuntime(ctx, dir, enabled)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close(context.WithoutCancel(ctx)) }()
	for _, store := range []*Store{r.Account, r.Foundation} {
		db := store.tenant.write
		if err = scrubTables(ctx, db, BackupOptions{KeepAlerts: true}); err != nil {
			return err
		}
		if _, err = db.ExecContext(ctx, mustSQL("sql/vacuum.sql")); err != nil {
			return err
		}
		if r.Account == r.Foundation {
			break
		}
	}
	return nil
}
