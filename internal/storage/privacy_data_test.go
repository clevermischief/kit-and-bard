package storage

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/battery"
	"kitandbard/internal/bookmarks"
	"kitandbard/internal/builder"
	"kitandbard/internal/history"
	"kitandbard/internal/library"
	"kitandbard/internal/modules"
	"kitandbard/internal/players"
	"kitandbard/internal/storage/tenantdb"
	"kitandbard/internal/studio"
	"kitandbard/internal/yoto"
)

func TestPrivacySummarySelectiveDeleteAndForgetPlayer(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	rt, err := OpenRuntimeModules(ctx, t.TempDir(), modules.Both)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rt.Close(context.Background()) }()

	seedPrivacyFixture(t, rt)
	assertCounts(t, mustPrivacySummary(t, rt), expectedCounts{players: 2, history: 2, battery: 2, bookmarks: 2, library: 1, drafts: 1})

	if deleted, err := rt.DeleteHistory(ctx, "p1"); err != nil || deleted != 1 {
		t.Fatalf("DeleteHistory(p1) = %d, %v; want 1, nil", deleted, err)
	}
	if deleted, err := rt.DeleteBattery(ctx, ""); err != nil || deleted != 2 {
		t.Fatalf("DeleteBattery(all) = %d, %v; want 2, nil", deleted, err)
	}
	report, found, err := rt.ForgetPlayer(ctx, "p1")
	if err != nil || !found || report.PlayerID != "p1" || report.BookmarkCount != 1 {
		t.Fatalf("ForgetPlayer(p1) = %+v, %v, %v", report, found, err)
	}
	assertCounts(t, mustPrivacySummary(t, rt), expectedCounts{players: 1, history: 1, battery: 0, bookmarks: 1, library: 1, drafts: 1})
}

type expectedCounts struct {
	players, history, battery, bookmarks, library, drafts int64
}

func mustPrivacySummary(t *testing.T, rt *Runtime) PrivacyCounts {
	t.Helper()
	counts, err := rt.PrivacySummary(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return counts
}

func assertCounts(t *testing.T, c PrivacyCounts, want expectedCounts) {
	t.Helper()
	if c.PlayersCount != want.players || c.HistoryCount != want.history || c.BatteryCount != want.battery ||
		c.BookmarkCount != want.bookmarks || c.LibraryCards != want.library || c.StudioDrafts != want.drafts {
		t.Fatalf("unexpected counts: got %+v, want %+v", c, want)
	}
}

func TestResetPreservesFoundationAndRecoversAfterInterruption(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	dir := t.TempDir()
	mediaDir := filepath.Join(dir, "studio-media")

	seedResetFixtureDir(t, dir)
	seedPartialResetMarker(t, dir)

	ran, err := FinishPendingReset(ctx, dir, mediaDir)
	if err != nil || !ran {
		t.Fatalf("FinishPendingReset = %v, %v; want true, nil", ran, err)
	}
	assertResetFilesCleared(t, dir)
	assertPostResetStores(t, dir)
}

func seedResetFixtureDir(t *testing.T, dir string) {
	t.Helper()
	ctx := t.Context()
	rt, err := OpenRuntimeModules(ctx, dir, modules.Both)
	if err != nil {
		t.Fatal(err)
	}
	seedPrivacyFixture(t, rt)
	admin, err := rt.Foundation.ClaimAdmin(ctx, tenantdb.ClaimAdminParams{Name: "Parent", PasswordHash: "hash-secret"})
	if err != nil {
		t.Fatal(err)
	}
	if err := rt.Foundation.CreateSession(ctx, tenantdb.CreateSessionParams{IDSha256: "tok-hash", UserID: admin.ID, CreatedAt: 1000, ExpiresAt: 999999}); err != nil {
		t.Fatal(err)
	}
	if err := rt.Account.SaveAccount(ctx, tenantdb.SaveAccountParams{RefreshCipher: []byte("sealed"), ClientID: "cid", RedirectUri: "https://home.example/yoto/callback", AccessExpiresAt: 5000}); err != nil {
		t.Fatal(err)
	}
	if err := rt.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "master.key"), []byte("keep-key"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{"artwork", "config-snapshots", "studio-media", "copy-spool", "backups"} {
		p := filepath.Join(dir, folder, "nested")
		if err := os.MkdirAll(p, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, "sample.dat"), []byte("data"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func seedPartialResetMarker(t *testing.T, dir string) {
	t.Helper()
	partial := resetPendingMarker{Version: 1, CreatedAt: 1700000000000, Done: []string{"dir:copy-spool"}}
	raw, err := json.Marshal(partial)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ResetPendingFile), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func assertResetFilesCleared(t *testing.T, dir string) {
	t.Helper()
	if _, err := os.Lstat(filepath.Join(dir, ResetPendingFile)); !os.IsNotExist(err) {
		t.Fatalf("reset marker still exists: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "master.key")); err != nil || string(got) != "keep-key" {
		t.Fatalf("master.key not preserved: %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "studio-media", "nested", "sample.dat")); err != nil {
		t.Fatal("unindexed file must survive reset", err)
	}
	for _, folder := range []string{"artwork", "config-snapshots", "backups"} {
		if _, err := os.Lstat(filepath.Join(dir, folder)); !os.IsNotExist(err) {
			t.Fatalf("household folder %q survived reset", folder)
		}
	}
}

func assertPostResetStores(t *testing.T, dir string) {
	t.Helper()
	ctx := t.Context()
	rt2, err := OpenRuntimeModules(ctx, dir, modules.Both)
	if err != nil {
		t.Fatalf("reopen after reset failed: %v", err)
	}
	defer func() { _ = rt2.Close(context.Background()) }()
	if admins, err := rt2.Foundation.AdminCount(ctx); err != nil || admins != 1 {
		t.Fatalf("admin account lost after reset: count=%d err=%v", admins, err)
	}
	if _, err := rt2.Foundation.FindSession(ctx, tenantdb.FindSessionParams{IDSha256: "tok-hash", ExpiresAt: 2000}); err != nil {
		t.Fatalf("admin session lost after reset: %v", err)
	}
	if acct, err := rt2.Account.Account(ctx); err != nil || acct.Status != "not_linked" || len(acct.RefreshCipher) != 0 {
		t.Fatalf("yoto_accounts not reset cleanly: %+v %v", acct, err)
	}
	assertCounts(t, mustPrivacySummary(t, rt2), expectedCounts{})
}

func TestResetRefusesSymlinkInsideHouseholdDir(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" {
		t.Skip("symlink refusal checked on Linux")
	}
	ctx := t.Context()
	dir := t.TempDir()
	outside := t.TempDir()
	victim := filepath.Join(outside, "keep-me.txt")
	if err := os.WriteFile(victim, []byte("important"), 0o600); err != nil {
		t.Fatal(err)
	}
	artDir := filepath.Join(dir, "artwork")
	if err := os.MkdirAll(artDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(artDir, "escape")); err != nil {
		t.Fatal(err)
	}
	if err := WriteResetPending(ctx, dir, time.Unix(1700000000, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := FinishPendingReset(ctx, dir, filepath.Join(dir, "studio-media")); err == nil {
		t.Fatal("reset traversed symlink instead of refusing")
	}
	if got, err := os.ReadFile(victim); err != nil || string(got) != "important" {
		t.Fatalf("symlink target was modified: %q %v", got, err)
	}
}

func TestResetSQLScriptsCoverEveryHouseholdTable(t *testing.T) {
	t.Parallel()
	sqlByOwner := map[string]string{
		"account": mustSQL("sql/reset-account.sql"),
		"library": mustSQL("sql/reset-library.sql"),
		"players": mustSQL("sql/reset-players.sql") + "\n" + mustSQL("sql/reset-players-owner.sql"),
		"studio":  mustSQL("sql/reset-studio.sql"),
	}
	for _, entry := range PrivacyTableInventory() {
		if entry.Scope == ScopeFoundation {
			for owner, body := range sqlByOwner {
				if strings.Contains(body, entry.Table) {
					t.Errorf("reset-%s.sql must never touch foundation table %q", owner, entry.Table)
				}
			}
			continue
		}
		body := sqlByOwner[entry.Owner]
		if !strings.Contains(body, entry.Table) {
			t.Errorf("reset-%s.sql does not mention household table %q", entry.Owner, entry.Table)
		}
	}
}

func seedPrivacyFixture(t *testing.T, rt *Runtime) {
	t.Helper()
	ctx := t.Context()
	if err := rt.Players.SavePlayerSnapshots(ctx, []players.Record{
		{ID: "p1", Name: "Bedroom", Model: "v3", Active: true, SortOrder: 0},
		{ID: "p2", Name: "Playroom", Model: "mini", Active: true, SortOrder: 1},
	}); err != nil {
		t.Fatal(err)
	}
	if err := rt.Library.SaveLibrary(ctx, library.Snapshot{SyncedAt: 1000, Cards: []yoto.LibraryCard{{ID: "c1", Title: "Story", Kind: "official"}}}); err != nil {
		t.Fatal(err)
	}
	if err := rt.Players.SaveHistory(ctx, []history.Entry{
		{ID: "h1", PlayerID: "p1", CardID: "c1", StartedAt: 1000, EndedAt: 2000},
		{ID: "h2", PlayerID: "p2", CardID: "c1", StartedAt: 3000, EndedAt: 4000},
	}, 0); err != nil {
		t.Fatal(err)
	}
	bat := int64(80)
	if err := rt.Players.SaveBattery(ctx, battery.Batch{Samples: []battery.BatterySample{
		{PlayerID: "p1", SessionID: "s1", At: 1000, Battery: &bat, BatteryAt: 1000, PolicyRevision: 1},
		{PlayerID: "p2", SessionID: "s2", At: 2000, Battery: &bat, BatteryAt: 2000, PolicyRevision: 1},
	}}); err != nil {
		t.Fatal(err)
	}
	cards := rt.Players.PlayerCards(rt.Library.LibraryAdmission())
	if _, err := cards.saveBookmark(ctx, bookmarks.Change{CardID: "c1", Enabled: true, Revision: 0, Now: 500}); err != nil {
		t.Fatal(err)
	}
	if err := cards.SaveBookmarkObservations(ctx, []bookmarks.Point{
		{ID: "b1", CardID: "c1", PlayerID: "p1", ChapterKey: "01", TrackKey: "01", Position: 10, ObservedAt: 1000},
		{ID: "b2", CardID: "c1", PlayerID: "p2", ChapterKey: "01", TrackKey: "01", Position: 20, ObservedAt: 2000},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Studio.CreateDraft(ctx, time.Unix(1000, 0), studio.Body{Draft: builder.Draft{Title: "My Draft"}}); err != nil {
		t.Fatal(err)
	}
}
