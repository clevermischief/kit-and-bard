package hardware

import (
	"context"
	"encoding/json"
	"errors"
	"kitandbard/internal/yoto"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUndoRecordAtomicReplacementRetentionAndCorruption(t *testing.T) {
	root := t.TempDir()
	s, f := workflows(t)
	cfg := f.configs["a"]
	before := yoto.DeviceConfig{"maxVolumeLimit": json.RawMessage(`"16"`)}
	record := UndoRecord{Before: before, AfterHash: fingerprint(cfg), At: 1000, Confirmed: true}
	for _, at := range []int64{1000, 2000} {
		record.At = at
		if err := SaveUndoRecord(t.Context(), root, "a", record); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 33 {
		if err := SaveSnapshot(t.Context(), root, "a", time.Unix(1800000000+int64(i), 0), cfg); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := ReadUndoRecord(t.Context(), root, "a")
	if err != nil || loaded.At != 2000 || !undoEligible(loaded, cfg) {
		t.Fatal("durable undo lost", err)
	}
	s.opts.ReadUndo = func(ctx context.Context, id string) (UndoRecord, error) { return ReadUndoRecord(ctx, root, id) }
	if v := sourceView(t, s); v.UndoStatus != "available" {
		t.Fatal("persisted journal unavailable")
	}
	if err := os.WriteFile(filepath.Join(snapshotDirectory(root, "a"), "undo.json"), []byte(`{"at":2} trailing`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadUndoRecord(t.Context(), root, "a"); err == nil {
		t.Fatal("corrupt journal accepted")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := SaveUndoRecord(ctx, root, "a", record); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled journal write")
	}
}

func TestEnabledAlarmOverlapAndCapacityValidation(t *testing.T) {
	s, f := workflows(t)
	f.configs["b"]["alarms"] = json.RawMessage(`["1111100,0700,j07m0,,,2,1"]`)
	v := sourceView(t, s)
	p, err := s.CopyPreview(t.Context(), "a", HardwareCopyRequest{Revision: v.Revision, Indices: []int{0}, TargetID: "b"})
	if err != nil || p.Overlaps != 1 || len(p.Added) != 1 {
		t.Fatal("enabled schedule overlap missing")
	}
	for _, input := range []HardwareCopyRequest{{Revision: v.Revision, Indices: []int{0, 0}, TargetID: "b"}, {Revision: v.Revision, Indices: []int{99}, TargetID: "b"}, {Revision: v.Revision, Indices: []int{0}, TargetID: "a"}} {
		if _, err := s.CopyPreview(t.Context(), "a", input); !errors.Is(err, ErrInvalid) {
			t.Fatal("invalid selection accepted")
		}
	}
	f.configs["a"]["alarms"] = json.RawMessage(`["0000000,0700,4OD25,,,2,0"]`)
	v = sourceView(t, s)
	if v.Alarms[0].Copyable {
		t.Fatal("alarm without repeat days is copyable")
	}
	if _, err := selectedAlarms(f.configs["a"], []int{0}); !errors.Is(err, ErrInvalid) {
		t.Fatal("alarm without repeat days copied")
	}
}

func TestOppositeCopyPreviewsDoNotDeadlock(t *testing.T) {
	s, _ := workflows(t)
	a := sourceView(t, s)
	b, err := s.Load(t.Context(), "b")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{}, 2)
	for _, pair := range []struct{ id, target, revision string }{{"a", "b", a.Revision}, {"b", "a", b.Revision}} {
		go func() {
			_, _ = s.CopyPreview(t.Context(), pair.id, HardwareCopyRequest{Revision: pair.revision, Indices: []int{0}, TargetID: pair.target})
			done <- struct{}{}
		}()
	}
	for range 2 {
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("opposite copy lock deadlock")
		}
	}
}
