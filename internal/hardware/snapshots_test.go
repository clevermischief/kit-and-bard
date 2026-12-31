package hardware

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestSnapshotsArePrivateAtomicAndBoundedPerPlayer(t *testing.T) {
	root := t.TempDir()
	_, f := fixture(t)
	now := time.Unix(1800000000, 0)
	for i := range 33 {
		if err := SaveSnapshot(t.Context(), root, "../../../player-one", now.Add(time.Duration(i)*time.Second), f.cfg); err != nil {
			t.Fatal(err)
		}
	}
	if err := SaveSnapshot(t.Context(), root, "player-two", now, f.cfg); err != nil {
		t.Fatal(err)
	}
	dirs, err := os.ReadDir(root)
	if err != nil || len(dirs) != 2 {
		t.Fatal("snapshot escaped root")
	}
	counts := 0
	for _, dir := range dirs {
		entries, err := os.ReadDir(filepath.Join(root, dir.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 30 && len(entries) != 1 {
			t.Fatal("retention is not per player")
		}
		counts += len(entries)
		checkSnapshotFiles(t, root, dir.Name(), entries)
	}
	if counts != 31 {
		t.Fatal("wrong retention")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if SaveSnapshot(ctx, root, "canceled", now, f.cfg) == nil {
		t.Fatal("canceled write ignored")
	}
}

func checkSnapshotFiles(t *testing.T, root, dir string, entries []os.DirEntry) {
	t.Helper()
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".tmp") {
			t.Fatal("partial snapshot left behind")
		}
	}
	info, err := os.Stat(filepath.Join(root, dir, entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatal("snapshot is not private")
	}
	raw, err := os.ReadFile(filepath.Join(root, dir, entries[0].Name()))
	if err != nil || !json.Valid(raw) || !strings.Contains(string(raw), "preserve-me") {
		t.Fatal("incomplete rollback evidence")
	}
}
