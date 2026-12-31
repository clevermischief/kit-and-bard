package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/apikey"
	"kitandbard/internal/media"
	"kitandbard/internal/modules"
	"kitandbard/internal/notify"
	"kitandbard/internal/services"
	"kitandbard/internal/storage"
	"kitandbard/internal/storage/tenantdb"
)

func TestPlainBackupRecovery(t *testing.T) { checkArchiveRecovery(t, "") }

// Use the same restore checks with the release 7-Zip binary in TestEncrypted7z.
func checkArchiveRecovery(t *testing.T, program string) {
	t.Helper()
	for name, enabled := range map[string]modules.Selection{"players": modules.Players, "studio": modules.Studio, "both": modules.Both} {
		t.Run(name, func(t *testing.T) {
			s, _, now := fixture(t, program)
			rt := archiveRuntime(t, s.opts.DataDir, enabled)
			s.opts.Copier = rt
			populateAccess(t, rt)
			if enabled.Studio() {
				s.opts.StudioMediaDir = t.TempDir()
				populateStudio(t, rt, s.opts.StudioMediaDir, *now)
			}
			if enabled.Players() {
				populatePlayers(t, rt)
			}
			dest := restoreArchive(t, s, program)
			restored := archiveRuntime(t, dest, enabled)
			checkAccess(t, restored)
			if enabled.Studio() {
				checkStudio(t, restored, dest, program != "")
			}
			if enabled.Players() {
				checkPlayers(t, restored, program != "")
			}
		})
	}
}

func archiveRuntime(t *testing.T, dir string, enabled modules.Selection) *storage.Runtime {
	t.Helper()
	rt, err := storage.OpenRuntimeModules(t.Context(), dir, enabled)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rt.Close(context.Background()) })
	return rt
}

func populateAccess(t *testing.T, rt *storage.Runtime) {
	t.Helper()
	ctx := t.Context()
	u, err := rt.Foundation.ClaimAdmin(ctx, tenantdb.ClaimAdminParams{Name: "parent", PasswordHash: "test-hash"})
	if err != nil {
		t.Fatal(err)
	}
	if err := rt.Foundation.CreateSession(ctx, tenantdb.CreateSessionParams{IDSha256: strings.Repeat("a", 64), UserID: u.ID, CreatedAt: 1, ExpiresAt: 5000}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{storage.GrantPlayers, storage.GrantStudio} {
		if err := rt.Account.Grant(id).SaveAccount(ctx, tenantdb.SaveAccountParams{RefreshCipher: []byte("example"), ClientID: "app"}); err != nil {
			t.Fatal(err)
		}
	}
}

func checkAccess(t *testing.T, rt *storage.Runtime) {
	t.Helper()
	ctx := t.Context()
	u, err := rt.Foundation.UserByName(ctx, "parent")
	if err != nil || u.PasswordHash != "test-hash" {
		t.Fatal("administrator was lost", err)
	}
	sessions, err := rt.Foundation.ListSessions(ctx, tenantdb.ListSessionsParams{UserID: u.ID, ExpiresAt: 2})
	if err != nil || len(sessions) != 0 {
		t.Fatal("old session survived", err)
	}
	for _, id := range []int64{storage.GrantPlayers, storage.GrantStudio} {
		a, err := rt.Account.Grant(id).Account(ctx)
		if err != nil || len(a.RefreshCipher) > 0 || a.Status != "not_linked" {
			t.Fatal("provider sign-in survived", id, err)
		}
	}
}

func populatePlayers(t *testing.T, rt *storage.Runtime) {
	t.Helper()
	ctx := t.Context()
	key := apikey.Key{Name: "Kitchen", AllPlayers: true, AllCards: true, Permissions: []string{"play"}, Preset: apikey.PresetAutomation, People: apikey.PeopleChosen, Theme: "dim", CreatedAt: 1000}
	if _, err := rt.Players.CreateKey(ctx, key, apikey.StoredSecret{Hash: strings.Repeat("b", 64), Sealed: "example"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Players.CreateNotifyChannel(ctx, notify.Stored{Channel: notify.Channel{Kind: notify.KindNtfy, Name: "Example", Enabled: true, Events: []string{notify.EventSystem}, Host: "example.test"}, Sealed: []byte("channel")}); err != nil {
		t.Fatal(err)
	}
}

func checkPlayers(t *testing.T, rt *storage.Runtime, encrypted bool) {
	t.Helper()
	key, err := rt.Players.KeyBySecret(t.Context(), strings.Repeat("b", 64))
	if err != nil || key.Name != "Kitchen" {
		t.Fatal("API key lookup changed", err)
	}
	ch, err := rt.Players.NotifyChannel(t.Context(), 1)
	if err != nil || string(ch.Sealed) != "channel" && encrypted || len(ch.Sealed) != 0 && !encrypted {
		t.Fatal("wrong alert credentials", err)
	}
}

func populateStudio(t *testing.T, rt *storage.Runtime, dir string, now time.Time) {
	t.Helper()
	files, err := media.New(media.Options{Store: rt.Studio, Dir: dir, Available: true, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := files.Save(t.Context(), media.KindAudio, "sample", "audio/mpeg", strings.NewReader("ID3example")); err != nil {
		t.Fatal(err)
	}
	row := services.Stored{Connection: services.Connection{Name: "Shelf", Host: "example.test", Features: []string{"covers"}, Grants: []string{"catalog"}, LastStatus: services.StatusOK, LastAt: now.UnixMilli()}, Sealed: []byte("connection")}
	if _, err := rt.Studio.CreateConnectedService(t.Context(), row); err != nil {
		t.Fatal(err)
	}
}

func checkStudio(t *testing.T, rt *storage.Runtime, dir string, encrypted bool) {
	t.Helper()
	service, err := rt.Studio.ConnectedService(t.Context(), 1)
	if err != nil || encrypted && string(service.Sealed) != "connection" || !encrypted && len(service.Sealed) != 0 {
		t.Fatal("wrong service credentials", err)
	}
	files, err := media.New(media.Options{Store: rt.Studio, Dir: filepath.Join(dir, "studio-media"), Available: true, Now: time.Now})
	if err != nil {
		t.Fatal(err)
	}
	f, _, err := files.Open(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(f)
	if err != nil || string(b) != "ID3example" {
		t.Fatal("wrong recording", err)
	}
}

func restoreArchive(t *testing.T, s *Service, program string) string {
	t.Helper()
	encrypted := program != ""
	spec := Spec{FileName: "example", Encrypted: encrypted, HideNames: true, Password: "lantern pickle orbit seventeen"}
	ready, err := s.Build(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}
	f, _, err := s.Take(ready.Token)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Done(f) }()
	dir := t.TempDir()
	extractForRecovery(t, program, dir, f, ready.Size)
	data := filepath.Join(dir, folder)
	master, err := os.ReadFile(filepath.Join(data, "master.key"))
	if encrypted {
		if err != nil || !bytes.Equal(master, []byte("0123456789abcdef0123456789abcdef")) {
			t.Fatal("wrong master key", err)
		}
	} else if !os.IsNotExist(err) {
		t.Fatal("plain ZIP included a master key", err)
	}
	return data
}

func extractForRecovery(t *testing.T, program, dir string, f *os.File, size int64) {
	t.Helper()
	if program != "" {
		cmd := exec.CommandContext(t.Context(), program, "x", "-o"+dir, f.Name())
		cmd.Stdin = strings.NewReader("lantern pickle orbit seventeen\n")
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
		return
	}
	z, err := zip.NewReader(f, size)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(dir, z); err != nil {
		t.Fatal(err)
	}
}
