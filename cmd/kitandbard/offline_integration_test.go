package main

import (
	"bytes"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"kitandbard/internal/modules"
	"kitandbard/internal/storage"
)

func TestOfflineOperatorPrepareActivateRestoreAndModes(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("real durable publication requires Linux")
	}
	root := t.TempDir()
	source, err := storage.Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	if err := source.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "master.key"), bytes.Repeat([]byte{0x5a}, 32), 0o600); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	recovery := filepath.Join(root, "cutover", "recovery-set")
	destination := filepath.Join(t.TempDir(), "restored")
	for _, args := range [][]string{
		{"prepare", "--offline", "--data-dir", root},
		{"prepare", "--offline", "--data-dir", root},
		{"verify", "--recovery-dir", recovery},
		{"activate", "--offline", "--data-dir", root},
		{"activate", "--offline", "--data-dir", root},
		{"restore", "--recovery-dir", recovery, "--destination", destination},
	} {
		if err := offlineCommand(t.Context(), args, io.Discard, logger); err != nil {
			t.Fatal(args[0], err)
		}
	}
	assertActivatedModeStartup(t, root)
	restored, err := storage.Open(t.Context(), destination)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = restored.Close(t.Context()) }()
	grant, err := restored.Account(t.Context())
	if err != nil || grant.Status != "needs_sign_in" || len(grant.RefreshCipher) != 0 {
		t.Fatal("restored provider grant unsafe", err)
	}
	for _, secret := range []string{"source_sha256", "key_sha256", "ZZZZZZZZ", "refresh_cipher"} {
		if strings.Contains(logs.String(), secret) {
			t.Fatal("operator log exposed private recovery evidence")
		}
	}
}

func assertActivatedModeStartup(t *testing.T, root string) {
	t.Helper()
	for _, mode := range []modules.Selection{modules.Players, modules.Studio, modules.Both} {
		r, err := storage.OpenRuntimeModules(t.Context(), root, mode)
		if err != nil {
			t.Fatal("activated startup", err)
		}
		if err := r.Check(t.Context()); err != nil {
			t.Fatal(err)
		}
		if err := r.Close(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
}
