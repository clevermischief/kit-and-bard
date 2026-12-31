package backup

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/storage"
)

func TestPasswordsFollowNIST(t *testing.T) {
	for password, want := range map[string]error{
		"short one":                      ErrPasswordShort,
		strings.Repeat("ab cd ", 22):     ErrPasswordLong,
		"tab\tinside a long phrase":      ErrPasswordCharacters,
		"my kit and bard backup 2026":    ErrPasswordContext,
		"MyYotoPlayersAtHome":            ErrPasswordContext,
		"aaaaaaaaaaaaaaaaaa":             ErrPasswordRepetitive,
		"horse!horse!horse!":             ErrPasswordRepetitive,
		"abcdefghijklmnopq":              ErrPasswordSequential,
		"0987654321098765":               ErrPasswordSequential,
		"qwertyuiopasdfgh":               ErrPasswordSequential,
		"password1234567890":             ErrPasswordCommon,
		"lantern pickle orbit seventeen": nil,
		"Grüße aus dem Bücherregal":      nil, // any characters, including Unicode and spaces
		"no composition rules needed":    nil,
	} {
		if got := Password(password).Check(); !errors.Is(got, want) {
			t.Errorf("%q: %v, want %v", password, got, want)
		}
	}
}

func TestFileNames(t *testing.T) {
	for name, want := range map[string]string{
		"20261104T130500-0500 kit-and-bard-backup": "20261104T130500-0500 kit-and-bard-backup.zip",
		"  Family backup (Nov).ZIP ":               "Family backup (Nov).zip",
		"Bücher":                                   "Bücher.zip",
	} {
		if got, err := fileName(name, false); err != nil || got != want {
			t.Errorf("%q: %q %v", name, got, err)
		}
	}
	for _, bad := range []string{"", "../escape", `a\b`, "a/b", ".hidden", "x:y", "tab\tname", strings.Repeat("a", 121)} {
		if _, err := fileName(bad, false); !errors.Is(err, ErrFileName) {
			t.Errorf("accepted %q", bad)
		}
	}
	if got, _ := fileName("plain.zip", true); got != "plain.7z" {
		t.Error(got)
	}
}

type fakeCopier struct{ keep []bool }

func (f *fakeCopier) Backup(_ context.Context, dir string, opts storage.BackupOptions) ([]string, error) {
	f.keep = append(f.keep, opts.KeepAlerts)
	if err := os.MkdirAll(filepath.Join(dir, "cutover", "owners"), 0o700); err != nil {
		return nil, err
	}
	return []string{"cutover/owners/players.db"}, os.WriteFile(filepath.Join(dir, "cutover", "owners", "players.db"), []byte("copy"), 0o600)
}

func fixture(t *testing.T, sevenZip string) (*Service, *fakeCopier, *time.Time) {
	t.Helper()
	data := t.TempDir()
	if err := os.WriteFile(filepath.Join(data, "master.key"), []byte("0123456789abcdef0123456789abcdef"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(data, "config-snapshots", "p1"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "config-snapshots", "p1", "undo.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 4, 18, 5, 0, 0, time.UTC)
	copier := &fakeCopier{}
	ny, _ := time.LoadLocation("America/New_York")
	s, err := New(Options{Copier: copier, DataDir: data, KeyPath: filepath.Join(data, "master.key"), SevenZip: sevenZip,
		Now: func() time.Time { return now }, Zone: func() *time.Location { return ny }, Random: rand.Reader, Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	return s, copier, &now
}

func TestPlainZipLeavesOutTheKeyAndIsServedOnce(t *testing.T) {
	s, copier, now := fixture(t, "")
	offer := s.Offer()
	if offer.Encryption || offer.DefaultName != "20261104T130500-0500-kit-and-bard-backup" {
		t.Fatalf("%+v", offer)
	}
	if _, err := s.Build(t.Context(), Spec{Encrypted: true, Password: "lantern pickle orbit seventeen", FileName: offer.DefaultName}); !errors.Is(err, ErrNoEncryption) {
		t.Fatal("encrypted without 7-Zip", err)
	}
	ready, err := s.Build(t.Context(), Spec{FileName: offer.DefaultName})
	if err != nil || ready.FileName != offer.DefaultName+".zip" || len(ready.SHA256) != 64 || ready.Size == 0 || copier.keep[0] {
		t.Fatalf("%+v %v %v", ready, err, copier.keep)
	}
	f, got, err := s.Take(ready.Token)
	if err != nil || got.SHA256 != ready.SHA256 {
		t.Fatal(err)
	}
	assertPlainZip(t, zipNames(t, f))
	if err := s.Done(f); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Take(ready.Token); !errors.Is(err, ErrNotFound) {
		t.Fatal("served twice")
	}
	if entries, _ := os.ReadDir(s.work()); len(entries) != 0 {
		t.Fatal("files left behind", entries)
	}
	again, _ := s.Build(t.Context(), Spec{FileName: "later"})
	*now = now.Add(Lifetime + time.Second)
	if _, _, err := s.Take(again.Token); !errors.Is(err, ErrNotFound) {
		t.Fatal("served after expiry")
	}
}

func assertPlainZip(t *testing.T, names []string) {
	t.Helper()
	for _, want := range []string{"RESTORE.txt", "kit-and-bard-data/cutover/owners/players.db", "kit-and-bard-data/config-snapshots/p1/undo.json"} {
		if !slices.Contains(names, want) {
			t.Fatal("missing", want, names)
		}
	}
	if slices.Contains(names, "kit-and-bard-data/master.key") {
		t.Fatal("a plain backup carried the master key")
	}
}

func zipNames(t *testing.T, f *os.File) []string {
	t.Helper()
	info, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	r, err := zip.NewReader(f, info.Size())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, file := range r.File {
		names = append(names, file.Name)
	}
	return names
}

// TestEncrypted7z runs only where the official 7-Zip is available, named by KB_TEST_7ZIP
// (the Docker check passes the bundled 7zzs). It proves the password reaches 7-Zip, file
// names are hidden and the master key is inside.
func TestEncrypted7z(t *testing.T) {
	program := os.Getenv("KB_TEST_7ZIP")
	if program == "" {
		t.Skip("KB_TEST_7ZIP not set")
	}
	checkArchiveRecovery(t, program)
	s, copier, _ := fixture(t, program)
	password := "Grüße lantern pickle orbit"
	ready, err := s.Build(t.Context(), Spec{Encrypted: true, Password: Password(password), HideNames: true, FileName: "family"})
	if err != nil || ready.FileName != "family.7z" || !copier.keep[0] {
		t.Fatal(ready, err)
	}
	f, _, err := s.Take(ready.Token)
	if err != nil {
		t.Fatal(err)
	}
	path := f.Name()
	defer func() { _ = s.Done(f) }()
	if out, err := exec.CommandContext(t.Context(), program, "l", "-pwrong-password-here", path).CombinedOutput(); err == nil || strings.Contains(string(out), "players.db") {
		t.Fatal("names readable without the password", string(out))
	}
	out, err := exec.CommandContext(t.Context(), program, "l", "-p"+password, path).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "master.key") || !strings.Contains(string(out), "RESTORE.txt") {
		t.Fatal(string(out), err)
	}
	if _, err := io.ReadAll(f); err != nil {
		t.Fatal(err)
	}
}
