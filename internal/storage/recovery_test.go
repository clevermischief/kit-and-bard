package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func recoveryFixture(t *testing.T) RecoveryRequest {
	t.Helper()
	snapshot, _ := preparationFixture(t)
	key := filepath.Join(t.TempDir(), "existing.key")
	if err := os.WriteFile(key, bytes.Repeat([]byte{0x5a}, 32), 0o600); err != nil {
		t.Fatal(err)
	}
	return RecoveryRequest{SnapshotPath: snapshot, MasterKeyFile: key, RecoveryDir: filepath.Join(t.TempDir(), "pinned")}
}

// Non-Linux tests exercise the state machine with injected durability; the public
// capability separately proves it refuses unsupported platforms before writing.
func testRecoverySync(ctx context.Context, root string) error {
	if runtime.GOOS == "linux" {
		return syncRecoveryDirectory(ctx, root)
	}
	return ctx.Err()
}

func TestRecoveryPinRetainsExactSourceAndFeedsPreparation(t *testing.T) {
	t.Parallel()
	request := recoveryFixture(t)
	report, err := pinRecoverySnapshot(t.Context(), request, testRecoverySync)
	if err != nil || report.State != "pinned" || !report.RestoreRequiresSignIn {
		t.Fatal("pin did not complete", err)
	}
	repeated, err := pinRecoverySnapshot(t.Context(), request, testRecoverySync)
	if err != nil || repeated != report {
		t.Fatal("pin did not resume idempotently", err)
	}
	retained := filepath.Join(request.RecoveryDir, "household.db")
	sourceBytes, err := os.ReadFile(request.SnapshotPath)
	if err != nil {
		t.Fatal(err)
	}
	retainedBytes, err := os.ReadFile(retained)
	if err != nil || !bytes.Equal(sourceBytes, retainedBytes) {
		t.Fatal("pin changed source bytes", err)
	}
	if err := os.Remove(request.SnapshotPath); err != nil {
		t.Fatal(err)
	}
	verified, err := VerifyRecoverySnapshot(t.Context(), request.RecoveryDir, request.MasterKeyFile)
	if err != nil || verified != report {
		t.Fatal("pin depended on original snapshot", err)
	}
	prepared, err := PrepareOwnerStores(t.Context(), retained, filepath.Join(t.TempDir(), "owners"))
	if err != nil || prepared.SourceSHA256 != report.SourceSHA256 || prepared.State != "prepared" {
		t.Fatal("retained source could not prepare owner stores", err)
	}

}

func TestRecoveryPinSurvivesOrdinaryBackupPruning(t *testing.T) {
	t.Parallel()
	request := recoveryFixture(t)
	store := openTestStore(t, t.TempDir())
	ordinary := t.TempDir()
	request.RecoveryDir = filepath.Join(ordinary, "cutover-recovery")
	if _, err := pinRecoverySnapshot(t.Context(), request, testRecoverySync); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		if err := backup(t.Context(), store.tenant.write, ordinary, "tenant"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := VerifyRecoverySnapshot(t.Context(), request.RecoveryDir, request.MasterKeyFile); err != nil {
		t.Fatal("ordinary retention deleted recovery pin", err)
	}
}

func TestRecoveryPinInterruptedPublicationRebuildsOnlyInactiveArtifacts(t *testing.T) {
	t.Parallel()
	// Sync boundaries: support probe, root creation, pinning checkpoint,
	// snapshot rename, pinned checkpoint. Every uncertain result must be resumable
	// or refused, never reported as a completed pin by the failed call.
	for failAt := 1; failAt <= 5; failAt++ {
		t.Run(string(rune('0'+failAt)), func(t *testing.T) {
			request := recoveryFixture(t)
			calls := 0
			failed := errors.New("injected directory sync failure")
			syncDir := func(ctx context.Context, root string) error {
				calls++
				if calls == failAt {
					return failed
				}
				return testRecoverySync(ctx, root)
			}
			if report, err := pinRecoverySnapshot(t.Context(), request, syncDir); !errors.Is(err, failed) || report != (RecoveryPin{}) {
				t.Fatal("uncertain publication claimed success", err)
			}
			if report, err := pinRecoverySnapshot(t.Context(), request, testRecoverySync); err != nil || report.State != "pinned" {
				t.Fatal("interrupted pin could not resume", err)
			}
		})
	}
}

func TestRecoveryPinPublicDurabilitySupport(t *testing.T) {
	t.Parallel()
	request := recoveryFixture(t)
	report, err := PinRecoverySnapshot(t.Context(), request)
	if runtime.GOOS == "linux" {
		if err != nil || report.State != "pinned" {
			t.Fatal("Linux durable pin failed", err)
		}
		return
	}
	if !errors.Is(err, ErrRecoveryDurability) {
		t.Fatal("unsupported durability claimed success", err)
	}
	if _, err := os.Lstat(request.RecoveryDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unsupported platform created recovery artifacts", err)
	}
}

func TestRecoveryPinRejectsChangedCheckpointAndArtifacts(t *testing.T) {
	t.Parallel()
	for _, change := range []string{"key", "source", "retained", "checkpoint", "unbound", "unknown", "wal"} {
		t.Run(change, func(t *testing.T) {
			request := recoveryFixture(t)
			if _, err := pinRecoverySnapshot(t.Context(), request, testRecoverySync); err != nil {
				t.Fatal(err)
			}
			mutateRecoveryFixture(t, request, change)
			if report, err := pinRecoverySnapshot(t.Context(), request, testRecoverySync); err == nil || report != (RecoveryPin{}) {
				t.Fatal("changed recovery state was accepted")
			}
		})
	}
}

func mutateRecoveryFixture(t *testing.T, request RecoveryRequest, change string) {
	t.Helper()
	path := request.MasterKeyFile
	raw := bytes.Repeat([]byte{0x6b}, 32)
	switch change {
	case "source":
		path = request.SnapshotPath
	case "retained":
		path = filepath.Join(request.RecoveryDir, "household.db")
	case "checkpoint":
		path = filepath.Join(request.RecoveryDir, "recovery.json")
		raw = []byte(`{"version":1}`)
	case "unbound":
		if err := os.Remove(filepath.Join(request.RecoveryDir, "recovery.json")); err != nil {
			t.Fatal(err)
		}
		return
	case "unknown":
		path = filepath.Join(request.RecoveryDir, "active-layout.json")
	case "wal":
		path = filepath.Join(request.RecoveryDir, "household.db-wal")
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRecoveryPinCheckpointsNeverContainKeyBytesOrCredentialFields(t *testing.T) {
	t.Parallel()
	request := recoveryFixture(t)
	report, err := pinRecoverySnapshot(t.Context(), request, testRecoverySync)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(request.RecoveryDir, "recovery.json"))
	if err != nil {
		t.Fatal(err)
	}
	var roundtrip RecoveryPin
	if json.Unmarshal(raw, &roundtrip) != nil || !reflect.DeepEqual(report, roundtrip) || bytes.Contains(raw, bytes.Repeat([]byte{0x5a}, 32)) || bytes.Contains(raw, []byte("refresh_cipher")) {
		t.Fatal("invalid or secret-bearing checkpoint")
	}
	var logs bytes.Buffer
	slog.New(slog.NewJSONHandler(&logs, nil)).Info("recovery", "request", request, "report", report)
	if strings.Contains(logs.String(), report.KeySHA256) || strings.Contains(logs.String(), request.MasterKeyFile) {
		t.Fatal("recovery evidence leaked into logs")
	}
}
