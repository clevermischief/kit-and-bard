package studio

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"kitandbard/internal/cardhistory"
)

func TestRestorePreviewRechecksCurrentCardAndOwnership(t *testing.T) {
	ctx := t.Context()
	s, _, y, w := editService(t, time.UnixMilli(400))
	first := y.bodies["cardA"]
	if err := s.observe(ctx, first, "sync", 0); err != nil {
		t.Fatal(err)
	}
	second := first
	second.Source = bytes.Replace(first.Source, []byte("Bedtime"), []byte("Renamed"), 1)
	if err := s.observe(ctx, second, "studio", 0); err != nil {
		t.Fatal(err)
	}
	y.bodies["cardA"] = second
	r := cardhistory.Selection{From: 1, Against: 2, Changes: []int{0}}
	p, err := s.RestoreEdition(ctx, "cardA", r, false)
	if err != nil || len(p.Changes) != 1 || p.Changes[0].Category != "title" || len(w.bodies) != 0 {
		t.Fatal(p, err)
	}
	r.Expected = p.Expected
	third := second
	third.Source = bytes.Replace(second.Source, []byte("Renamed"), []byte("Outside"), 1)
	y.bodies["cardA"] = third
	if _, err = s.RestoreEdition(ctx, "cardA", r, true); !errors.Is(err, ErrCardChanged) || len(w.bodies) != 0 {
		t.Fatal(err)
	}
	p, err = s.RestoreEdition(ctx, "cardA", r, false)
	if err != nil || !p.Changes[0].Conflict {
		t.Fatal(p, err)
	}
	r.Expected = p.Expected
	if _, err = s.RestoreEdition(ctx, "cardA", r, true); !errors.Is(err, ErrCardChanged) || len(w.bodies) != 0 {
		t.Fatal(err)
	}
	confirmHistoryRestore(t, s, y, w, r)
}
func TestUnconfirmedWriteIsNotRetried(t *testing.T) {
	s, store, y, w := editService(t, time.UnixMilli(400))
	ctx := t.Context()
	fresh := y.bodies["cardA"]
	w.y = nil
	if err := s.writeEdition(ctx, fresh, []byte(`{"cardId":"cardA","title":"Changed"}`), "studio", 0); !errors.Is(err, ErrSaveUncertain) {
		t.Fatal(err)
	}
	if len(w.bodies) != 1 || len(store.versions) != 1 {
		t.Fatal("unconfirmed edition", len(w.bodies), len(store.versions))
	}
}

func confirmHistoryRestore(t *testing.T, s *Service, y *fakeYoto, w *fakeWriter, r cardhistory.Selection) {
	t.Helper()
	ctx := t.Context()
	var err error
	r.AcceptConflicts = true
	if _, err = s.RestoreEdition(ctx, "cardA", r, true); err != nil || len(w.bodies) != 1 {
		t.Fatal(err)
	}
	if history, err := s.Timeline(ctx, "cardA"); err != nil || len(history.Editions) != 4 {
		t.Fatal(history, err)
	}
	y.own = nil
	if _, err = s.RestoreEdition(ctx, "cardA", r, false); !errors.Is(err, ErrNotEditable) {
		t.Fatal(err)
	}
}
