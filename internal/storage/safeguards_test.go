package storage

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"kitandbard/internal/history"
	"kitandbard/internal/media"
	"kitandbard/internal/modules"
)

func TestResetOnlyDeletesIndexedOriginals(t *testing.T) {
	resetIndexed(t, false)
	resetIndexed(t, true)
}

func resetIndexed(t *testing.T, custom bool) {
	ctx, dir := t.Context(), t.TempDir()
	root := filepath.Join(dir, "studio-media")
	if custom {
		root = t.TempDir()
	} else if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	rt, err := OpenRuntime(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("family")
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	_, err = rt.Studio.AddMedia(ctx, time.Now(), media.Item{SHA256: digest, Bytes: int64(len(data)), Kind: "audio", ContentType: "audio/wav", Name: "fixture.wav"})
	if err != nil {
		t.Fatal(err)
	}
	if err = rt.Close(ctx); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"unrelated", digest} {
		if err = os.WriteFile(filepath.Join(root, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err = WriteResetPending(ctx, dir, time.Now()); err != nil {
		t.Fatal(err)
	}
	if ok, e := FinishPendingReset(ctx, dir, root); e != nil || !ok {
		t.Fatal(ok, e)
	}
	if _, e := os.Stat(filepath.Join(root, "unrelated")); e != nil {
		t.Errorf("unrelated file lost (custom %v)", custom)
	}
	if _, e := os.Stat(filepath.Join(root, digest)); !os.IsNotExist(e) {
		t.Error("original survived")
	}
}

func TestDeleteRejectsPreDeleteFlush(t *testing.T) {
	for _, scope := range []string{"", "p1"} {
		ctx := t.Context()
		rt, err := OpenRuntime(ctx, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rt.Close(ctx) }()
		seedPrivacyFixture(t, rt)
		if _, err = rt.DeleteHistory(ctx, scope); err != nil {
			t.Fatal(err)
		}
		before := mustPrivacySummary(t, rt).HistoryCount
		row := history.Entry{ID: "h1", PlayerID: "p1", CardID: "c1", StartedAt: 1000, EndedAt: 3500}
		if err = rt.Players.SaveHistory(ctx, []history.Entry{row}, 0); err != nil {
			t.Fatal(err)
		}
		if mustPrivacySummary(t, rt).HistoryCount != before {
			t.Errorf("stale playback restored after deletion for %q", scope)
		}
		row.RecordingRevision = 1
		row.ID = "new"
		if err = rt.Players.SaveHistory(ctx, []history.Entry{row}, 0); err != nil {
			t.Fatal(err)
		}
		if mustPrivacySummary(t, rt).HistoryCount != before+1 {
			t.Error("fresh playback lost")
		}
	}
}

func TestBackupDoesNotRestoreConsent(t *testing.T) {
	ctx := t.Context()
	rt, err := OpenRuntime(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rt.Close(ctx) }()
	if err = rt.Foundation.SaveCheckinSettings(ctx, CheckinState{Enabled: true, InstallID: "fixture"}); err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	if _, err = rt.Backup(ctx, dest, BackupOptions{}); err != nil {
		t.Fatal(err)
	}
	copyRT, err := OpenRuntime(ctx, dest)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = copyRT.Close(ctx) }()
	got, err := copyRT.Foundation.CheckinSettings(ctx)
	if err != nil || got.Enabled || got.InstallID != "" {
		t.Fatal("check-in restored", err)
	}
}

func TestSanitizeColdRestore(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	seedResetFixtureDir(t, dir)
	if err := SanitizeCopy(ctx, dir, modules.Both); err != nil {
		t.Fatal(err)
	}
	rt, err := OpenRuntime(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rt.Close(ctx) }()
	for _, grant := range []int64{GrantPlayers, GrantStudio} {
		account, e := rt.Account.Grant(grant).Account(ctx)
		if e != nil || len(account.RefreshCipher) > 0 || account.Status != "not_linked" {
			t.Fatal("restored sign-in", e)
		}
	}
	if mustPrivacySummary(t, rt).HistoryCount != 2 {
		t.Fatal("lost household records")
	}
}

func TestResetRejectsOverlapsBeforeClearingRecords(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	seedResetFixtureDir(t, dir)
	for _, mediaDir := range []string{dir, filepath.Dir(dir), filepath.Join(dir, "artwork")} {
		if err := ValidateResetMedia(ctx, dir, mediaDir); err == nil {
			t.Fatal("overlap accepted", mediaDir)
		}
	}
	if err := WriteResetPending(ctx, dir, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := FinishPendingReset(ctx, dir, dir); err == nil {
		t.Fatal("overlap accepted on restart")
	}
	if _, err := os.Stat(filepath.Join(dir, "artwork", "nested", "sample.dat")); err != nil {
		t.Fatal(err)
	}
}
