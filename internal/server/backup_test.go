package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/backup"
	"kitandbard/internal/modules"
	"kitandbard/internal/storage"
)

type stubCopier struct{}

func (stubCopier) Backup(_ context.Context, dir string, _ storage.BackupOptions) ([]string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return []string{"players.db"}, os.WriteFile(filepath.Join(dir, "players.db"), []byte("copy"), 0o600)
}

func TestBackupRoutesBuildOnceAndRefuseWeakPasswords(t *testing.T) {
	f, _, events := inspectorFixture(t, "none", nil)
	data := t.TempDir()
	key := filepath.Join(data, "master.key")
	if err := os.WriteFile(key, []byte("key"), 0o600); err != nil {
		t.Fatal(err)
	}
	service, err := backup.New(backup.Options{Copier: stubCopier{}, DataDir: data, KeyPath: key, Now: time.Now,
		Zone: func() *time.Location { return time.UTC }, Random: rand.Reader, Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"},
		Accounts: &AccountOptions{Modules: modules.Players, AuthMode: "none", Local: f.local, Vault: f.vault, Now: time.Now, Random: rand.Reader, Players: events, Library: &testLibrary{}, Backup: service}})
	if err != nil {
		t.Fatal(err)
	}
	assertBackupRoutes(t, f)
}

func assertBackupRoutes(t *testing.T, f *accountFixture) {
	t.Helper()
	if w := f.request(t, "GET", "/api/v1/backup", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"encryption":false`) {
		t.Fatal(w.Code, w.Body)
	}
	if w := f.request(t, "POST", "/api/v1/backup", `{"encrypted":true,"password":"short","hide_names":true,"file_name":"x"}`); w.Code != 400 || !strings.Contains(w.Body.String(), "backup_encryption_unavailable") {
		t.Fatal(w.Code, w.Body)
	}
	if w := f.request(t, "POST", "/api/v1/backup", `{"encrypted":false,"password":"","hide_names":true,"file_name":"../x"}`); w.Code != 400 || !strings.Contains(w.Body.String(), "invalid_file_name") {
		t.Fatal(w.Code, w.Body)
	}
	w := f.request(t, "POST", "/api/v1/backup", `{"encrypted":false,"password":"","hide_names":true,"file_name":"Family backup"}`)
	var ready backup.Ready
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &ready) != nil || len(ready.SHA256) != 64 {
		t.Fatal(w.Code, w.Body)
	}
	got := f.request(t, "GET", "/api/v1/backup/"+ready.Token, "")
	if got.Code != 200 || !strings.Contains(got.Header().Get("Content-Disposition"), `filename="Family backup.zip"`) || int64(got.Body.Len()) != ready.Size || got.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(got.Code, got.Header())
	}
	if again := f.request(t, "GET", "/api/v1/backup/"+ready.Token, ""); again.Code != 404 {
		t.Fatal("served twice", again.Code)
	}
}

type brokenMediaBackup struct{ BackupSource }

func (brokenMediaBackup) Build(context.Context, backup.Spec) (backup.Ready, error) {
	return backup.Ready{}, storage.ErrBackupMedia
}

func TestBackupReportsMissingOriginalsAndBoundsLargeTransfers(t *testing.T) {
	now := time.Unix(1800000000, 0)
	a := &accountHandlers{opts: AccountOptions{Backup: brokenMediaBackup{}, Now: func() time.Time { return now }}, logger: slog.New(slog.DiscardHandler)}
	w := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/backup", strings.NewReader(`{"file_name":"Example"}`))
	a.buildBackup(w, req)
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "backup_media_unavailable") {
		t.Errorf("missing file needs specific recovery advice, got %d %s", w.Code, w.Body)
	}
	if len(w.deadlines) != 1 || !w.deadlines[0].After(now.Add(5*time.Minute)) {
		t.Error("response can time out before the build deadline")
	}
}
