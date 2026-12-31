package storage

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRecoveryPinCancellationLeavesResumableInactiveState(t *testing.T) {
	t.Parallel()
	request := recoveryFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	syncDir := func(ctx context.Context, root string) error {
		calls++
		if calls == 4 { // Snapshot renamed, but completion is not published.
			cancel()
		}
		return testRecoverySync(ctx, root)
	}
	if report, err := pinRecoverySnapshot(ctx, request, syncDir); !errors.Is(err, context.Canceled) || report != (RecoveryPin{}) {
		t.Fatal("cancellation claimed a completed pin", err)
	}
	if _, err := VerifyRecoverySnapshot(t.Context(), request.RecoveryDir, request.MasterKeyFile); err == nil {
		t.Fatal("incomplete snapshot was accepted as pinned")
	}
	if _, err := pinRecoverySnapshot(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal("canceled copy could not resume", err)
	}
}

func TestRecoveryPinDetectsKeyChangeDuringCopyAndRefusesRebinding(t *testing.T) {
	t.Parallel()
	request := recoveryFixture(t)
	calls := 0
	syncDir := func(ctx context.Context, root string) error {
		calls++
		if calls == 4 {
			if err := os.WriteFile(request.MasterKeyFile, bytes.Repeat([]byte{0x6b}, 32), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return testRecoverySync(ctx, root)
	}
	if report, err := pinRecoverySnapshot(t.Context(), request, syncDir); err == nil || report != (RecoveryPin{}) {
		t.Fatal("key change during copying was accepted")
	}
	if report, err := pinRecoverySnapshot(t.Context(), request, testRecoverySync); err == nil || report != (RecoveryPin{}) {
		t.Fatal("restart rebound old evidence to a different key")
	}
}

func TestRecoveryPinRejectsSourceSidecarsAndInvalidKeysBeforeCreatingState(t *testing.T) {
	t.Parallel()
	for _, invalid := range []string{"wal", "journal", "short-key", "missing-key"} {
		t.Run(invalid, func(t *testing.T) {
			request := recoveryFixture(t)
			invalidateRecoveryInput(t, request, invalid)
			if _, err := pinRecoverySnapshot(t.Context(), request, testRecoverySync); err == nil {
				t.Fatal("unsafe recovery input was accepted")
			}
			if _, err := os.Lstat(request.RecoveryDir); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("invalid input created recovery artifacts", err)
			}
		})
	}
}

func TestRecoveryCheckpointDoesNotTruncateHardlinkedKey(t *testing.T) {
	t.Parallel()
	request := recoveryFixture(t)
	if _, err := pinRecoverySnapshot(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(request.MasterKeyFile, filepath.Join(request.RecoveryDir, "recovery.json.tmp")); err != nil {
		t.Skip("filesystem does not support this hardlink test", err)
	}
	if _, err := pinRecoverySnapshot(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal("checkpoint replacement failed", err)
	}
	key, err := os.ReadFile(request.MasterKeyFile)
	if err != nil || !bytes.Equal(key, bytes.Repeat([]byte{0x5a}, 32)) {
		t.Fatal("checkpoint rewrite modified the existing master key", err)
	}
}

func invalidateRecoveryInput(t *testing.T, request RecoveryRequest, invalid string) {
	t.Helper()
	path := request.MasterKeyFile
	if invalid == "missing-key" {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		return
	}
	if invalid == "wal" || invalid == "journal" {
		path = request.SnapshotPath + "-" + invalid
	}
	if err := os.WriteFile(path, []byte("invalid"), 0o600); err != nil {
		t.Fatal(err)
	}
}
