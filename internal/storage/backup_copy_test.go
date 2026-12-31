package storage

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kitandbard/internal/notify"
	"kitandbard/internal/services"
	"kitandbard/internal/storage/tenantdb"
)

// A backup copy never carries the Yoto sign-in; alert secrets stay only when asked.
// The copy opens as an ordinary data directory.
func TestBackupCopiesScrubSecretsAndOpen(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	r, err := OpenRuntime(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close(context.Background()) })
	if err := r.Account.SaveAccount(t.Context(), tenantdb.SaveAccountParams{ID: GrantPlayers, RefreshCipher: []byte("sealed-refresh"), ClientID: "client", RedirectUri: "https://example.test/cb", AccessExpiresAt: 99}); err != nil {
		t.Fatal(err)
	}
	sealed := []byte("sealed-channel")
	id, err := r.Players.CreateNotifyChannel(t.Context(), notify.Stored{Channel: notify.Channel{Kind: notify.KindNtfy, Name: "Family", Enabled: true, Events: []string{notify.EventSystem}, Host: "ntfy.example.test"}, Sealed: sealed})
	if err != nil {
		t.Fatal(err)
	}
	for _, keep := range []bool{false, true} {
		dir := t.TempDir()
		written, err := r.Backup(t.Context(), dir, BackupOptions{KeepAlerts: keep})
		if err != nil || !slices.Contains(written, "tenants/default.db") || !slices.Contains(written, "catalog.db") {
			t.Fatal(written, err)
		}
		copied := openTestStore(t, dir)
		grant, err := copied.Grant(GrantPlayers).Account(t.Context())
		if err != nil || len(grant.RefreshCipher) != 0 || grant.Status != "not_linked" || grant.ClientID != "" {
			t.Fatalf("sign-in survived the backup: %+v %v", grant, err)
		}
		channel, err := copied.NotifyChannel(t.Context(), id)
		if err != nil || channel.Name != "Family" || bytes.Equal(channel.Sealed, sealed) != keep {
			t.Fatalf("keep alerts %v: %+v %v", keep, channel, err)
		}
	}
}

// An activated owner layout restores from a plain backup without its key, because nothing
// sealed is left; an encrypted backup keeps alert secrets, so it still needs its key.
func TestActivatedBackupRestoresWithoutTheKeyOnlyWhenNothingIsSealed(t *testing.T) {
	t.Parallel()
	request := recoverySetFixture(t, declaredSchema("tenant"))
	if _, err := activateRecoverableStores(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	r, err := OpenRuntime(t.Context(), request.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close(context.Background()) })
	if _, err := r.Players.CreateNotifyChannel(t.Context(), notify.Stored{Channel: notify.Channel{Kind: notify.KindNtfy, Name: "Family", Enabled: true, Events: []string{notify.EventSystem}, Host: "ntfy.example.test"}, Sealed: []byte("sealed")}); err != nil {
		t.Fatal(err)
	}
	for _, keep := range []bool{false, true} {
		dir := t.TempDir()
		written, err := r.Backup(t.Context(), dir, BackupOptions{KeepAlerts: keep})
		if err != nil || !slices.Contains(written, "active-layout.json") || !slices.Contains(written, "cutover/owners/players.db") {
			t.Fatal(written, err)
		}
		restored, err := OpenRuntime(t.Context(), dir)
		if err != nil {
			t.Fatal("restored backup did not open", err)
		}
		if restored.RequiresExistingKey() != keep {
			t.Errorf("keep alerts %v: requires the old key %v", keep, restored.RequiresExistingKey())
		}
		if err := restored.Close(context.Background()); err != nil {
			t.Fatal(err)
		}
		if !keep {
			assertKeyNeededWithoutMarker(t, dir)
		}
	}
}

// backedUpService is an activated installation with one connected service, and that service
// as it is after a backup of the given kind has been restored.
func backedUpService(t *testing.T, keep bool) (restored *Runtime, dir string, before, after services.Stored) {
	t.Helper()
	request := recoverySetFixture(t, declaredSchema("tenant"))
	if _, err := activateRecoverableStores(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	r, err := OpenRuntime(t.Context(), request.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close(context.Background()) })
	before = services.Stored{Connection: services.Connection{Name: "Household audio", Host: "audio.example.test", Features: []string{"covers"},
		LastStatus: services.StatusOK, LastAt: 1}, Sealed: []byte("sealed-address-and-key")}
	id, err := r.Studio.CreateConnectedService(t.Context(), before)
	if err != nil {
		t.Fatal(err)
	}
	dir = t.TempDir()
	if _, err := r.Backup(t.Context(), dir, BackupOptions{KeepAlerts: keep}); err != nil {
		t.Fatal(err)
	}
	if restored, err = OpenRuntime(t.Context(), dir); err != nil {
		t.Fatal("restored backup did not open", err)
	}
	t.Cleanup(func() { _ = restored.Close(context.Background()) })
	if after, err = restored.Studio.ConnectedService(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	return restored, dir, before, after
}

// A plain backup leaves out a connected service's address and key, and an encrypted one
// keeps them, as with alert channels. Only the plain one restores without its key.
func TestBackupKeepsConnectedServiceSecretsOnlyWhenEncrypted(t *testing.T) {
	t.Parallel()
	for _, keep := range []bool{false, true} {
		restored, _, before, after := backedUpService(t, keep)
		if after.Name != before.Name || bytes.Equal(after.Sealed, before.Sealed) != keep || (!keep && len(after.Sealed) != 0) {
			t.Errorf("keep %v: %+v", keep, after)
		}
		if restored.RequiresExistingKey() != keep {
			t.Errorf("keep %v: requires the old key %v", keep, restored.RequiresExistingKey())
		}
	}
}

// A restored plain backup may make a new master key only while no connected service holds a
// secret sealed with the old one: its marker alone is not enough once something is sealed again.
func TestRestoredBackupKeepsItsKeyOnceAConnectedServiceIsSealed(t *testing.T) {
	t.Parallel()
	restored, dir, before, _ := backedUpService(t, false)
	if _, err := restored.Studio.CreateConnectedService(t.Context(), before); err != nil {
		t.Fatal(err)
	}
	if err := restored.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	again, err := OpenRuntime(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = again.Close(context.Background()) }()
	if !again.RequiresExistingKey() {
		t.Error("a new master key may be made while a connected service's secret is sealed with the old one")
	}
}

// Without the plain backup's marker, a missing key still stops startup.
func assertKeyNeededWithoutMarker(t *testing.T, dir string) {
	t.Helper()
	if err := os.Remove(filepath.Join(dir, RestoreMarker)); err != nil {
		t.Fatal(err)
	}
	restored, err := OpenRuntime(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = restored.Close(context.Background()) }()
	if !restored.RequiresExistingKey() {
		t.Fatal("an activated layout without the marker may replace its key")
	}
}
