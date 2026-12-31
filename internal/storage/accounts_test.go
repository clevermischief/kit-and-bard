package storage

import (
	"context"
	"path/filepath"
	"testing"

	"kitandbard/internal/storage/accountdb"
	"kitandbard/internal/storage/tenantdb"
)

func TestCredentialMutationsUseFullSyncAndRestoreOrdinaryPragmas(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	if _, err := s.tenant.write.ExecContext(t.Context(), testSQL(t, "require_durable_accounts.sql")); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveAccount(t.Context(), tenantdb.SaveAccountParams{
		RefreshCipher: []byte("ciphertext"), ClientID: "client", RedirectUri: "https://example.test/yoto/callback",
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.BeginRefresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := s.CancelUnsentRefresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := s.BeginRefresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := s.RequireSignIn(t.Context()); err != nil {
		t.Fatal(err)
	}
	assertPoolPragmas(t, s.tenant.write)
}

func TestGrantsAreIndependentRows(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	studio := s.Grant(GrantStudio)
	if a, err := studio.Account(t.Context()); err != nil || a.Status != "not_linked" || a.ID != GrantStudio {
		t.Fatalf("fresh Studio grant = %+v, %v", a, err)
	}
	for _, step := range []func() error{
		func() error {
			return s.SaveAccount(t.Context(), tenantdb.SaveAccountParams{RefreshCipher: []byte("players"), ClientID: "players-app", ID: GrantStudio})
		},
		func() error {
			return studio.SaveAccount(t.Context(), tenantdb.SaveAccountParams{RefreshCipher: []byte("studio"), ClientID: "studio-app"})
		},
		func() error { return studio.BeginRefresh(t.Context()) },
		func() error { return s.RequireSignIn(t.Context()) },
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	players, err := s.Account(t.Context())
	if err != nil || players.Status != "needs_sign_in" || players.ClientID != "players-app" {
		t.Fatalf("Players grant = %+v, %v (a caller's ID must not pick the row)", players, err)
	}
	got, err := studio.Account(t.Context())
	if err != nil || got.Status != "ok" || string(got.RefreshCipher) != "studio" || got.RefreshInProgress != 1 || got.ClientID != "studio-app" {
		t.Fatalf("Studio grant changed with Players: %+v, %v", got, err)
	}
}

func TestStudioGrantMigrationKeepsPlayersGrant(t *testing.T) {
	t.Parallel()
	db, steps := versionOneAccountOwner(t)
	s := &Store{tenant: db}
	if _, err := db.write.ExecContext(t.Context(), "UPDATE yoto_accounts SET refresh_cipher = X'6b657074', client_id = 'players-app', status = 'ok'"); err != nil {
		t.Fatal(err)
	}
	for _, step := range steps[1:] {
		if err := applyMigration(t.Context(), db.write, step); err != nil {
			t.Fatal(err)
		}
	}
	players, err := s.Account(t.Context())
	if err != nil || players.Status != "ok" || string(players.RefreshCipher) != "kept" || players.ClientID != "players-app" {
		t.Fatalf("Players grant after upgrade = %+v, %v", players, err)
	}
	if studio, err := s.Grant(GrantStudio).Account(t.Context()); err != nil || studio.Status != "not_linked" || len(studio.RefreshCipher) != 0 {
		t.Fatalf("Studio grant after upgrade = %+v, %v", studio, err)
	}
}

// versionOneAccountOwner is an account owner store as the version-one schema left it.
func versionOneAccountOwner(t *testing.T) (*database, []migration) {
	t.Helper()
	db, err := openDatabase(t.Context(), filepath.Join(t.TempDir(), "account.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.close(context.Background()) })
	steps, err := loadMigrations("account")
	if err != nil || len(steps) < 2 {
		t.Fatal("account migrations", err)
	}
	if err := applyMigration(t.Context(), db.write, steps[0]); err != nil {
		t.Fatal(err)
	}
	if err := accountdb.New(db.write).InitializeAccount(t.Context()); err != nil {
		t.Fatal(err)
	}
	return db, steps
}
