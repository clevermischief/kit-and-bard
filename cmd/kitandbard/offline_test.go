package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"kitandbard/internal/instancelock"
	"kitandbard/internal/storage"
)

func TestOfflineArgumentsAreExplicitAndActionSpecific(t *testing.T) {
	for _, args := range [][]string{
		{}, {"--help"}, {"prepare", "--help"},
	} {
		if _, err := parseOffline(args, io.Discard); !errors.Is(err, flag.ErrHelp) {
			t.Fatal(args, err)
		}
	}
	for _, args := range [][]string{
		{"unknown"}, {"prepare"}, {"prepare", "--data-dir", "existing"}, {"prepare", "--offline"},
		{"verify"}, {"restore", "--recovery-dir", "set"},
		{"verify", "--recovery-dir", "set", "--data-dir", "unrelated"},
		{"activate", "--offline", "--data-dir", "existing", "extra"},
	} {
		if _, err := parseOffline(args, io.Discard); err == nil {
			t.Fatal("accepted ambiguous arguments", args)
		}
	}
	opts, err := parseOffline([]string{"prepare", "--data-dir", "existing", "--offline"}, io.Discard)
	if err != nil || opts.key != filepath.Join("existing", "master.key") {
		t.Fatal(opts, err)
	}
}

func TestOfflineRefusalDoesNotInitializeStorage(t *testing.T) {
	root := filepath.Join(t.TempDir(), "absent")
	logger := slog.New(slog.DiscardHandler)
	if err := offlineCommand(t.Context(), []string{"activate", "--data-dir", root}, io.Discard, logger); err == nil {
		t.Fatal("missing acknowledgement accepted")
	}
	if _, err := os.Lstat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("refusal initialized data")
	}
}

func TestOfflineLockPrecedesCutover(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("durable cutover is Linux-only")
	}
	root := t.TempDir()
	held, err := instancelock.Acquire(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Close() }()
	logger := slog.New(slog.DiscardHandler)
	err = offlineCommand(t.Context(), []string{"prepare", "--data-dir", root, "--offline"}, io.Discard, logger)
	if !errors.Is(err, instancelock.ErrBusy) {
		t.Fatal("cutover bypassed live process lock", err)
	}
	if _, err := os.Lstat(filepath.Join(root, "cutover")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("blocked command wrote cutover state")
	}
}

func TestOfflineUnsupportedPlatformDoesNotWrite(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("unsupported-platform guard")
	}
	root := filepath.Join(t.TempDir(), "absent")
	logger := slog.New(slog.DiscardHandler)
	err := offlineCommand(context.Background(), []string{"prepare", "--data-dir", root, "--offline"}, &bytes.Buffer{}, logger)
	if !errors.Is(err, storage.ErrRecoveryDurability) {
		t.Fatal(err)
	}
	if _, err := os.Lstat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unsupported command initialized data")
	}
}

func TestServerOwnershipPrecedesStoreCreation(t *testing.T) {
	root := t.TempDir()
	held, err := instancelock.Acquire(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Close() }()
	getenv := func(name string) string {
		switch name {
		case "LISTEN_ADDR":
			return "127.0.0.1:0"
		case "DATA_DIR":
			return root
		case "APP_MODULES":
			return "studio"
		default:
			panic("configuration read before exclusive ownership")
		}
	}
	logger := slog.New(slog.DiscardHandler)
	if err := run(logger, getenv); !errors.Is(err, instancelock.ErrBusy) {
		t.Fatal("server bypassed ownership", err)
	}
	if _, err := os.Lstat(filepath.Join(root, "foundation.db")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("busy server created stores")
	}
}
