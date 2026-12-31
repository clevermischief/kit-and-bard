package hardware

import (
	"context"
	"encoding/json"
	"errors"
	"kitandbard/internal/yoto"
	"maps"
	"sync"
	"testing"
	"time"
)

type workflowFixture struct {
	mu         sync.Mutex
	configs    map[string]yoto.DeviceConfig
	records    map[string]UndoRecord
	writes     map[string]int
	hidden     map[string]bool
	fail       map[string]bool
	recordFail bool
}

func workflows(t *testing.T) (*Service, *workflowFixture) {
	t.Helper()
	f := &workflowFixture{configs: make(map[string]yoto.DeviceConfig), records: make(map[string]UndoRecord), writes: make(map[string]int), hidden: make(map[string]bool), fail: make(map[string]bool)}
	for _, id := range []string{"a", "b", "c"} {
		f.configs[id] = yoto.DeviceConfig{"maxVolumeLimit": json.RawMessage(`"8"`), "alarms": json.RawMessage(`[]`), "future": json.RawMessage(`{"preserve":true}`)}
	}
	f.configs["a"]["alarms"] = json.RawMessage(`["1111100,0700,4OD25,,,4,1","1111100,0800,j07m0,,,2,0"]`)
	opts := Options{Epoch: "workflows", Now: func() time.Time { return time.Unix(1800000000, 0) }, AccountVersion: func() uint64 { return 1 }, Allowed: func(id string) bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		_, ok := f.configs[id]
		return ok && !f.hidden[id]
	},
		Read: func(ctx context.Context, id string) (yoto.DeviceConfig, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return maps.Clone(f.configs[id]), ctx.Err()
		},
		Write: func(ctx context.Context, id string, cfg yoto.DeviceConfig, _ uint64, guard func() bool) error {
			if !guard() {
				return ErrUnavailable
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			f.writes[id]++
			f.configs[id] = maps.Clone(cfg)
			if f.fail[id] {
				return errors.New("ambiguous transport")
			}
			return ctx.Err()
		},
		Snapshot: func(context.Context, string, time.Time, yoto.DeviceConfig) error { return nil },
		ReadUndo: func(_ context.Context, id string) (UndoRecord, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return f.records[id], nil
		},
		SaveUndo: func(_ context.Context, id string, record UndoRecord) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.recordFail {
				return errors.New("private-path")
			}
			f.records[id] = record
			return nil
		},
	}
	s, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	return s, f
}

func sourceView(t *testing.T, s *Service) HardwareView {
	t.Helper()
	view, err := s.Load(t.Context(), "a")
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func TestCopyPreviewDuplicatesOverlapsAndScopedApply(t *testing.T) {
	s, f := workflows(t)
	view := sourceView(t, s)
	f.configs["b"]["alarms"] = json.RawMessage(`["1111100,0700,4OD25,,,4,1","1111100,0800,4OD25,,,1,1","opaque-format"]`)
	preview, err := s.CopyPreview(t.Context(), "a", HardwareCopyRequest{Revision: view.Revision, Indices: []int{0, 1}, TargetID: "b"})
	if err != nil || preview.Duplicates != 1 || len(preview.Added) != 1 || preview.Unknown != 1 || f.writes["b"] != 0 {
		t.Fatal("bad read-only preview", err)
	}
	if preview.Overlaps != 0 {
		t.Fatal("disabled addition treated as ringing overlap")
	}
	result, err := s.CopyApply(t.Context(), "a", HardwareCopyApply{TargetID: "b", Token: preview.Token})
	if err != nil || len(result.Alarms) != 4 || result.UndoStatus != "available" {
		t.Fatal("copy failed", err)
	}
	assertCopyPreserves(t, f)
	if _, err := s.CopyApply(t.Context(), "a", HardwareCopyApply{TargetID: "b", Token: preview.Token}); !errors.Is(err, ErrConflict) || f.writes["b"] != 1 {
		t.Fatal("copy replay")
	}
	again, err := s.CopyPreview(t.Context(), "a", HardwareCopyRequest{Revision: view.Revision, Indices: []int{0, 1}, TargetID: "b"})
	if err != nil || again.Token != "" || again.Duplicates != 2 {
		t.Fatal("duplicates not skipped")
	}
}

func TestCopyRejectsSourceOrDestinationChangesAndPreservesPartialSuccess(t *testing.T) {
	s, f := workflows(t)
	view := sourceView(t, s)
	b, err := s.CopyPreview(t.Context(), "a", HardwareCopyRequest{Revision: view.Revision, Indices: []int{0}, TargetID: "b"})
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.CopyPreview(t.Context(), "a", HardwareCopyRequest{Revision: view.Revision, Indices: []int{0}, TargetID: "c"})
	if err != nil {
		t.Fatal(err)
	}
	f.configs["c"]["maxVolumeLimit"] = json.RawMessage(`"6"`)
	if _, err := s.CopyApply(t.Context(), "a", HardwareCopyApply{TargetID: "b", Token: b.Token}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CopyApply(t.Context(), "a", HardwareCopyApply{TargetID: "c", Token: c.Token}); !errors.Is(err, ErrConflict) || f.writes["c"] != 0 || f.writes["b"] != 1 {
		t.Fatal("partial result lost")
	}
	changed, err := s.CopyPreview(t.Context(), "a", HardwareCopyRequest{Revision: view.Revision, Indices: []int{1}, TargetID: "b"})
	if err != nil {
		t.Fatal(err)
	}
	f.configs["a"]["maxVolumeLimit"] = json.RawMessage(`"7"`)
	if _, err := s.CopyApply(t.Context(), "a", HardwareCopyApply{TargetID: "b", Token: changed.Token}); !errors.Is(err, ErrConflict) || f.writes["b"] != 1 {
		t.Fatal("stale source used")
	}
}

func TestCopyUnknownFieldsVisibilityAndAmbiguousOutcomes(t *testing.T) {
	s, f := workflows(t)
	f.configs["a"]["alarms"] = json.RawMessage(`["1111100,0700,4OD25,unknown,,4,1"]`)
	v := sourceView(t, s)
	if v.Alarms[0].Copyable {
		t.Fatal("unknown fields copyable")
	}
	if _, err := s.CopyPreview(t.Context(), "a", HardwareCopyRequest{Revision: v.Revision, Indices: []int{0}, TargetID: "b"}); !errors.Is(err, ErrInvalid) {
		t.Fatal("unknown fields copied")
	}
	f.configs["a"]["alarms"] = json.RawMessage(`["1111100,0700,4OD25,,,4,1"]`)
	v = sourceView(t, s)
	p, err := s.CopyPreview(t.Context(), "a", HardwareCopyRequest{Revision: v.Revision, Indices: []int{0}, TargetID: "b"})
	if err != nil {
		t.Fatal(err)
	}
	f.fail["b"] = true
	if _, err := s.CopyApply(t.Context(), "a", HardwareCopyApply{TargetID: "b", Token: p.Token}); !errors.Is(err, ErrUncertain) {
		t.Fatal("ambiguous copy confirmed")
	}
	b, err := s.Load(t.Context(), "b")
	if err != nil || b.UndoStatus != "unconfirmed" {
		t.Fatal("ambiguous copy offered undo")
	}
	f.hidden["a"] = true
	if _, err := s.CopyApply(t.Context(), "a", HardwareCopyApply{TargetID: "b", Token: p.Token}); err == nil || f.writes["b"] != 1 {
		t.Fatal("hidden source replayed")
	}
}

func TestUndoPreviewConfirmationRestartAndNoRedo(t *testing.T) {
	s, f := workflows(t)
	v := sourceView(t, s)
	saved, err := s.Change(t.Context(), "a", HardwareChange{Revision: v.Revision, Action: "volume", DayMax: pointer(4)})
	if err != nil || saved.UndoStatus != "available" {
		t.Fatal("undo missing", err)
	}
	restarted, err := New(s.opts)
	if err != nil {
		t.Fatal(err)
	}
	v = sourceView(t, restarted)
	p, err := restarted.UndoPreview(t.Context(), "a", v.Revision)
	if err != nil || p.Restore.DayMax == nil || *p.Restore.DayMax != 8 || f.writes["a"] != 1 {
		t.Fatal("bad undo preview", err)
	}
	undone, err := restarted.UndoApply(t.Context(), "a", p.Token)
	if err != nil || *undone.DayMax != 8 || undone.UndoStatus != "none" || f.writes["a"] != 2 {
		t.Fatal("undo failed", err)
	}
	if _, err := restarted.UndoApply(t.Context(), "a", p.Token); !errors.Is(err, ErrConflict) {
		t.Fatal("undo replayed")
	}
}

func TestUndoGuardsLaterChangesAndPersistenceFailure(t *testing.T) {
	s, f := workflows(t)
	v := sourceView(t, s)
	saved, err := s.Change(t.Context(), "a", HardwareChange{Revision: v.Revision, Action: "volume", DayMax: pointer(4)})
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.UndoPreview(t.Context(), "a", saved.Revision)
	if err != nil {
		t.Fatal(err)
	}
	f.configs["a"]["future"] = json.RawMessage(`"external edit"`)
	if _, err := s.UndoApply(t.Context(), "a", p.Token); !errors.Is(err, ErrConflict) || f.writes["a"] != 1 {
		t.Fatal("undo overwrote later change")
	}
	v = sourceView(t, s)
	if v.UndoStatus != "changed" {
		t.Fatal("stale undo offered")
	}
	f.recordFail = true
	if _, err := s.Change(t.Context(), "a", HardwareChange{Revision: v.Revision, Action: "volume", DayMax: pointer(3)}); err == nil || f.writes["a"] != 1 {
		t.Fatal("write without durable undo marker")
	}
}

func assertCopyPreserves(t *testing.T, f *workflowFixture) {
	t.Helper()
	if string(f.configs["b"]["maxVolumeLimit"]) != `"8"` || string(f.configs["b"]["future"]) != `{"preserve":true}` || f.writes["a"] != 0 {
		t.Fatal("copy changed unrelated/source fields")
	}
}
