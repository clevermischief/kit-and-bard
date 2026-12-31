package hardware

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

type fakePlayer struct {
	mu                    sync.Mutex
	cfg                   yoto.DeviceConfig
	writes, snapshots     int
	writeErr, snapshotErr bool
	corrupt               bool
	allowed               atomic.Bool
	account               atomic.Uint64
}

func fixture(t *testing.T) (*Service, *fakePlayer) {
	t.Helper()
	f := &fakePlayer{cfg: yoto.DeviceConfig{"maxVolumeLimit": json.RawMessage(`"16"`), "nightMaxVolumeLimit": json.RawMessage(`"4"`),
		"dayTime": json.RawMessage(`"07:00"`), "nightTime": json.RawMessage(`"19:00"`), "alarms": json.RawMessage(`["1111100,0730,4OD25,keep,unknown,4,0"]`), "futureField": json.RawMessage(`{"private":"preserve-me"}`)}}
	f.allowed.Store(true)
	f.account.Store(1)
	s, err := New(Options{Epoch: "test-epoch", Now: func() time.Time { return time.Unix(1800000000, 0) }, Allowed: func(string) bool { return f.allowed.Load() }, AccountVersion: f.account.Load,
		Read: func(ctx context.Context, _ string) (yoto.DeviceConfig, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return maps.Clone(f.cfg), ctx.Err()
		},
		Write: func(_ context.Context, _ string, cfg yoto.DeviceConfig, _ uint64, guard func() bool) error {
			if !guard() {
				return ErrUnavailable
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			f.writes++
			f.cfg = maps.Clone(cfg)
			if f.corrupt {
				f.cfg["futureField"] = json.RawMessage(`"changed"`)
			}
			if f.writeErr {
				return errors.New("private response")
			}
			return nil
		},
		Snapshot: func(context.Context, string, time.Time, yoto.DeviceConfig) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.snapshots++
			if f.snapshotErr {
				return errors.New("private/path")
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return s, f
}

func load(t *testing.T, s *Service) HardwareView {
	t.Helper()
	v, err := s.Load(t.Context(), "p")
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func pointer[T any](value T) *T { return &value }

func TestDayNightSavePreservesFullBlockAndRepresentation(t *testing.T) {
	s, f := fixture(t)
	v := load(t, s)
	if v.DayMax == nil || *v.DayMax != 16 || !v.AlarmsSupported || !v.Alarms[0].Editable {
		t.Fatal("projection missing supported values")
	}
	change := HardwareChange{Revision: v.Revision, Action: "volume", DayMax: pointer(10), NightMax: pointer(0), DayStarts: pointer("08:30"), NightStarts: pointer("20:00")}
	after, err := s.Change(t.Context(), "p", change)
	if err != nil || after.NightMax == nil || *after.NightMax != 0 || after.Revision == v.Revision {
		t.Fatal("save failed", err)
	}
	assertVolumeBlock(t, f)

	if _, err := s.Change(t.Context(), "p", change); !errors.Is(err, ErrConflict) || f.writes != 1 {
		t.Fatal("duplicate mutation replayed")
	}
}

func TestExternalChangesAndSnapshotFailuresDoNotWrite(t *testing.T) {
	s, f := fixture(t)
	v := load(t, s)
	f.cfg["futureField"] = json.RawMessage(`"changed outside dashboard"`)
	if _, err := s.Change(t.Context(), "p", HardwareChange{Revision: v.Revision, Action: "volume", DayMax: pointer(8)}); !errors.Is(err, ErrConflict) || f.writes != 0 {
		t.Fatal("stale full block replaced")
	}
	v = load(t, s)
	f.snapshotErr = true
	if _, err := s.Change(t.Context(), "p", HardwareChange{Revision: v.Revision, Action: "volume", DayMax: pointer(8)}); err == nil || f.writes != 0 {
		t.Fatal("write without snapshot")
	}
}

func TestUncertainWriteOrReadbackConsumesRevision(t *testing.T) {
	for _, corrupt := range []bool{false, true} {
		t.Run(map[bool]string{false: "transport", true: "verification"}[corrupt], func(t *testing.T) {
			s, f := fixture(t)
			v := load(t, s)
			f.corrupt = corrupt
			f.writeErr = !corrupt
			change := HardwareChange{Revision: v.Revision, Action: "volume", DayMax: pointer(9)}
			if _, err := s.Change(t.Context(), "p", change); !errors.Is(err, ErrUncertain) {
				t.Fatal("ambiguous outcome confirmed")
			}
			if _, err := s.Change(t.Context(), "p", change); !errors.Is(err, ErrConflict) || f.writes != 1 {
				t.Fatal("uncertain write replayed")
			}
			f.corrupt = false
			f.writeErr = false
			fresh := load(t, s)
			if fresh.DayMax == nil || *fresh.DayMax != 9 {
				t.Fatal("explicit reload did not discover applied write")
			}
		})
	}
}

func TestHiddenAndRelinkedPlayersAreRejectedAtDispatch(t *testing.T) {
	for _, hidden := range []bool{true, false} {
		t.Run(map[bool]string{true: "hidden", false: "relinked"}[hidden], func(t *testing.T) {
			s, f := fixture(t)
			v := load(t, s)
			original := s.opts.Snapshot
			s.opts.Snapshot = func(ctx context.Context, id string, at time.Time, cfg yoto.DeviceConfig) error {
				err := original(ctx, id, at, cfg)
				if hidden {
					f.allowed.Store(false)
				} else {
					f.account.Add(1)
				}
				return err
			}
			if _, err := s.Change(t.Context(), "p", HardwareChange{Revision: v.Revision, Action: "volume", DayMax: pointer(8)}); err == nil || f.writes != 0 {
				t.Fatal("obsolete/hidden target written")
			}
		})
	}
}

func TestConcurrentDuplicateWaitsThenFailsWithoutReplay(t *testing.T) {
	s, f := fixture(t)
	v := load(t, s)
	entered, release := make(chan struct{}), make(chan struct{})
	original := s.opts.Write
	s.opts.Write = func(ctx context.Context, id string, cfg yoto.DeviceConfig, account uint64, guard func() bool) error {
		close(entered)
		select {
		case <-release:
		case <-ctx.Done():
			return ctx.Err()
		}
		return original(ctx, id, cfg, account, guard)
	}
	change := HardwareChange{Revision: v.Revision, Action: "volume", DayMax: pointer(8)}
	first, second := make(chan error, 1), make(chan error, 1)
	go func() { _, err := s.Change(t.Context(), "p", change); first <- err }()
	<-entered
	go func() { _, err := s.Change(t.Context(), "p", change); second <- err }()
	close(release)
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	if err := <-second; !errors.Is(err, ErrConflict) {
		t.Fatal("duplicate accepted")
	}
	if f.writes != 1 {
		t.Fatal("multiple writes")
	}
}

func assertVolumeBlock(t *testing.T, f *fakePlayer) {
	t.Helper()
	for key, want := range map[string]string{"maxVolumeLimit": `"10"`, "futureField": `{"private":"preserve-me"}`, "alarms": `["1111100,0730,4OD25,keep,unknown,4,0"]`} {
		if string(f.cfg[key]) != want {
			t.Fatal("unrelated config/representation changed")
		}
	}
	if f.writes != 1 || f.snapshots != 1 {
		t.Fatal("write/snapshot count")
	}
}

func TestWaitingForConfigLockHonorsCancellation(t *testing.T) {
	s, _ := fixture(t)
	p, err := s.acquire(t.Context(), "p")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { <-p.gate }()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.Load(ctx, "p"); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled waiter ignored")
	}
}
