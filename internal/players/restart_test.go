package players_test

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/players"
	"kitandbard/internal/storage"
	"kitandbard/internal/yoto"
)

type publishedFleet struct {
	mu      sync.Mutex
	status  string
	players []actor.Snapshot
	replace bool
}

func source(t *testing.T, repository players.Repository) (*players.Service, *publishedFleet) {
	t.Helper()
	fleet := &publishedFleet{}
	service, err := players.New(t.Context(), players.Options{Repository: repository, Logger: slog.New(slog.DiscardHandler),
		Publish: func(status string, snapshots []actor.Snapshot, replace bool) {
			fleet.mu.Lock()
			defer fleet.mu.Unlock()
			fleet.status, fleet.players, fleet.replace = status, snapshots, replace
		}})
	if err != nil {
		t.Fatal(err)
	}
	return service, fleet
}

func (f *publishedFleet) snapshots() []actor.Snapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]actor.Snapshot{}, f.players...)
}

func database(t *testing.T, root string) (*storage.Store, func()) {
	t.Helper()
	store, err := storage.Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	closeStore := func() {
		once.Do(func() {
			if err := store.Close(context.Background()); err != nil {
				t.Error(err)
			}
		})
	}
	t.Cleanup(closeStore)
	return store, closeStore
}

func snapshot(id string) actor.Snapshot {
	battery, volume, charging := int64(0), int64(25), false
	return actor.Snapshot{Player: actor.Identity{ID: id, Name: "Original " + id, Model: "minie"},
		Connection: "online", Playback: "playing", CardPresence: "physical", CardID: "story", LastCardID: "story",
		TrackTitle: "Chapter one", Battery: &battery, Volume: &volume, Charging: &charging, ObservedAt: 1800000000000}
}

func unknown(id string) actor.Snapshot {
	return actor.Project(actor.New(snapshot(id).Player), time.Unix(1800000010, 0))
}

func TestRestartRestoresHistoryOnlyAfterCurrentDiscovery(t *testing.T) {
	root := t.TempDir()
	store, closeStore := database(t, root)
	first, initialFleet := source(t, store)
	first.Update("ready", []actor.Snapshot{snapshot("a"), snapshot("b")})
	collection, err := first.Preferences(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	_, err = first.SavePreferences(t.Context(), players.Change{Revision: collection.Revision,
		Players: []players.Preference{{ID: "b", Alias: "Travel bag"}, {ID: "a", Alias: "Reading nook", Hidden: true}}})
	if err != nil || len(initialFleet.snapshots()) != 1 || !initialFleet.replace {
		t.Fatal("hidden player was published or preferences were not broadcast as a replacement")
	}
	closeStore()
	reopened, _ := database(t, root)
	restored, fleet := source(t, reopened)
	restored.Update("unavailable", nil)
	if len(fleet.snapshots()) != 0 {
		t.Fatal("disk records invented a current-account fleet")
	}
	restored.Update("ready", []actor.Snapshot{unknown("a"), unknown("b")})
	visible := fleet.snapshots()
	if len(visible) != 1 || visible[0].Player.Name != "Travel bag" || visible[0].Player.ID != "b" {
		t.Fatal("restart lost visibility, alias or order")
	}
	assertHistorical(t, visible[0])
	collection, err = restored.Preferences(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	_, err = restored.SavePreferences(t.Context(), players.Change{Revision: collection.Revision,
		Players: []players.Preference{{ID: "b", Alias: "Travel bag"}, {ID: "a", Alias: "Reading nook"}}})
	if err != nil {
		t.Fatal(err)
	}
	visible = fleet.snapshots()
	if len(visible) != 2 || visible[1].Player.Name != "Reading nook" {
		t.Fatal("unhiding did not restore historical player")
	}
	assertHistorical(t, visible[1])
	assertAckDoesNotReviveHistory(t, restored, fleet)
}

func assertAckDoesNotReviveHistory(t *testing.T, restored *players.Service, fleet *publishedFleet) {
	t.Helper()
	ack, err := actor.Decode(yoto.TopicResponse, []byte(`{"status":{"status":"OK"}}`))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000010, 0)
	online := actor.Project(actor.Apply(actor.New(snapshot("a").Player), ack, now), now)
	restored.Update("ready", []actor.Snapshot{online, unknown("b")})
	visible := fleet.snapshots()
	if visible[1].Connection != "online" || visible[1].Battery != nil || visible[1].Charging != nil || visible[1].Playback != "unknown" || visible[1].CardID != "" {
		t.Fatal("ACK revived historical readings or playback")
	}
}

func assertHistorical(t *testing.T, snapshot actor.Snapshot) {
	t.Helper()
	if snapshot.Connection != "unknown" || snapshot.Playback != "unknown" || snapshot.CardPresence != "unknown" ||
		snapshot.CardID != "" || snapshot.TrackTitle != "" || snapshot.LastCardID != "story" || snapshot.ObservedAt != 1800000000000 ||
		snapshot.Battery == nil || *snapshot.Battery != 0 || snapshot.Charging == nil || *snapshot.Charging {
		t.Fatalf("restored state promoted stale evidence or lost zero/false: %+v", snapshot)
	}
}

func TestRemovedAndUnrelatedPlayersDoNotInheritSnapshots(t *testing.T) {
	store, _ := database(t, t.TempDir())
	service, _ := source(t, store)
	service.Update("ready", []actor.Snapshot{snapshot("previous-account-player")})
	if err := service.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	current, fleet := source(t, store)
	current.Update("ready", []actor.Snapshot{unknown("new-account-player")})
	visible := fleet.snapshots()
	if len(visible) != 1 || visible[0].LastCardID != "" || visible[0].Battery != nil || visible[0].ObservedAt != 0 {
		t.Fatal("current account inherited previous player's state")
	}
	current.Update("needs_sign_in", nil)
	if len(fleet.snapshots()) != 0 {
		t.Fatal("broken sign-in exposed saved snapshots")
	}
}
