package storage

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"kitandbard/internal/notify"
)

func TestNotifyChannelsRoundTripWithRevisionsAndDeliveries(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	sealed := []byte{0, 1, 2, 250}
	id, err := s.CreateNotifyChannel(t.Context(), notify.Stored{Channel: notify.Channel{Kind: notify.KindNtfy, Name: "Family", Enabled: true,
		Events: []string{notify.EventBatteryEvening}, Host: "ntfy.example.test"}, Sealed: sealed})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.NotifyChannel(t.Context(), id)
	if err != nil || !got.Enabled || got.Revision != 1 || !bytes.Equal(got.Sealed, sealed) || !slices.Equal(got.Events, []string{notify.EventBatteryEvening}) {
		t.Fatalf("read back: %+v %v", got, err)
	}
	got.Name, got.Events, got.Enabled = "Ops", []string{}, false
	if err := s.UpdateNotifyChannel(t.Context(), got); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateNotifyChannel(t.Context(), got); !errors.Is(err, notify.ErrConflict) {
		t.Fatalf("stale update: %v", err)
	}
	assertNotifyDeliveryAndDelete(t, s, got)
}

func assertNotifyDeliveryAndDelete(t *testing.T, s *Store, got notify.Stored) {
	t.Helper()
	id := got.ID
	if err := s.RecordNotifyDelivery(t.Context(), id, notify.StatusSent, 1800000000000); err != nil {
		t.Fatal(err)
	}
	all, err := s.NotifyChannels(t.Context())
	if err != nil || len(all) != 1 || all[0].Name != "Ops" || all[0].Revision != 2 || all[0].LastStatus != notify.StatusSent || len(all[0].Events) != 0 {
		t.Fatalf("list: %+v %v", all, err)
	}
	if err := s.DeleteNotifyChannel(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.NotifyChannel(t.Context(), id); !errors.Is(err, notify.ErrNotFound) {
		t.Fatal("deleted channel still readable")
	}
	if err := s.UpdateNotifyChannel(t.Context(), got); !errors.Is(err, notify.ErrNotFound) || !errors.Is(s.DeleteNotifyChannel(t.Context(), id), notify.ErrNotFound) {
		t.Fatal("missing channel was not reported")
	}
}

func TestWebPushChannelsAreStored(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	id, err := s.CreateNotifyChannel(t.Context(), notify.Stored{Channel: notify.Channel{Kind: notify.KindWebPush, Name: "Phone", Enabled: true,
		Events: []string{notify.EventBatteryLevel}, Host: "push.example.test"}, Sealed: []byte{9}})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.NotifyChannel(t.Context(), id); err != nil || got.Kind != notify.KindWebPush {
		t.Fatalf("read back: %+v %v", got, err)
	}
	if _, err := s.CreateNotifyChannel(t.Context(), notify.Stored{Channel: notify.Channel{Kind: "pager", Name: "x", Events: []string{}}, Sealed: []byte{9}}); err == nil {
		t.Fatal("unknown kind stored")
	}
}
