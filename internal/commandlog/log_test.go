package commandlog

import (
	"context"
	"errors"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/yoto"
)

type memoryStore struct{ entries []CommandEntry }

func (m *memoryStore) AddCommand(_ context.Context, e CommandEntry) error {
	e.ID = int64(len(m.entries) + 1)
	m.entries = append(m.entries, e)
	return nil
}

func (m *memoryStore) Commands(context.Context, Filter) ([]CommandEntry, error) {
	return m.entries, nil
}
func (m *memoryStore) PruneCommands(context.Context, int64) error { return nil }

func testLog(t *testing.T) (*Log, *memoryStore) {
	t.Helper()
	store := &memoryStore{}
	log, err := New(store, func() time.Time { return time.UnixMilli(1800000000000) }, func(id string) string { return "Name of " + id })
	if err != nil {
		t.Fatal(err)
	}
	return log, store
}

func TestCommanderRecordsEverySendWithItsSource(t *testing.T) {
	log, store := testLog(t)
	sent := 0
	c := Commander{Log: log, Next: func(_ context.Context, _ string, r actor.ControlRequest) error {
		sent++
		if r.Action == "pause" {
			return actor.ErrControlUncertain
		}
		return nil
	}}
	ctx := WithSource(t.Context(), CommandSource{Kind: KindKey, ID: 4, Name: "Speaker bridge", Via: "herald", ClientIP: "192.168.1.20"})
	start := &yoto.CardSelection{CardID: "abc12", ChapterKey: "02"}
	if err := c.Command(ctx, "player-1", actor.ControlRequest{Action: "card_start", Start: start}); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(c.Command(ctx, "player-1", actor.ControlRequest{Action: "pause"}), actor.ErrControlUncertain) {
		t.Fatal("the send's own error must come back unchanged")
	}
	if sent != 2 || len(store.entries) != 2 {
		t.Fatal("not every send was recorded", sent, len(store.entries))
	}
	first, second := store.entries[0], store.entries[1]
	if first.PlayerName != "Name of player-1" || first.Detail.CardID != "abc12" || first.Detail.ChapterKey != "02" || first.Result != "sent" {
		t.Fatalf("first %+v", first)
	}
	if first.Source.Kind != KindKey || first.Source.Name != "Speaker bridge" || first.Source.ClientIP != "192.168.1.20" || first.At != 1800000000000 {
		t.Fatalf("source %+v", first.Source)
	}
	if second.Result != "no_answer" {
		t.Fatal("result", second.Result)
	}
}

func TestAddressesOnlyForKeysAndNoneMeansKitAndBard(t *testing.T) {
	log, store := testLog(t)
	web := WithSource(t.Context(), CommandSource{Kind: KindWeb, Via: "player_controls", ClientIP: "192.168.1.30"})
	if err := log.Record(web, "p", "stop", CommandDetail{}, ""); err != nil {
		t.Fatal(err)
	}
	if err := log.Record(t.Context(), "p", "stop", CommandDetail{}, "sent"); err != nil {
		t.Fatal(err)
	}
	if store.entries[0].Source.ClientIP != "" {
		t.Fatal("a dashboard entry kept a client address")
	}
	if store.entries[1].Source.Kind != KindSystem {
		t.Fatal("a command with no source must be Kit & Bard's own", store.entries[1].Source)
	}
}

func TestStreamsAreKeptByHostOnly(t *testing.T) {
	if got := StreamHost("https://bridge.example/s/AbCd1234"); got != "bridge.example" {
		t.Fatal(got)
	}
	if got := StreamHost("::not a url"); got != "" {
		t.Fatal(got)
	}
}
