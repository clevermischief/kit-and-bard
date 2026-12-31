package cards

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/yoto"
)

type memoryTitles struct {
	mu     sync.Mutex
	rows   map[string]Title
	writes int
}

func (m *memoryTitles) LoadCardTitles(context.Context) ([]Title, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var rows []Title
	for _, row := range m.rows {
		rows = append(rows, row)
	}
	return rows, nil
}

func (m *memoryTitles) SaveCardTitle(ctx context.Context, row Title) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows[row.ID] = row
	m.writes++
	return nil
}

type resolverFixture struct {
	repo    *memoryTitles
	mu      sync.Mutex
	fleet   Fleet
	calls   atomic.Int32
	account atomic.Uint64
}

func resolverOptions() (*resolverFixture, Options) {
	f := &resolverFixture{repo: &memoryTitles{rows: make(map[string]Title)}}
	return f, Options{Repository: f.repo, Now: time.Now, AccountVersion: f.account.Load, Logger: slog.New(slog.DiscardHandler),
		Fetch: func(context.Context, string) (yoto.CardTitleInfo, error) {
			f.calls.Add(1)
			return yoto.CardTitleInfo{Title: "Invented story", UpdatedAt: "v1"}, nil
		},
		Publish: func(fleet Fleet) { f.mu.Lock(); defer f.mu.Unlock(); f.fleet = fleet },
	}
}

func runResolver(t *testing.T, opts Options) (*Resolver, func()) {
	t.Helper()
	r, err := New(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); r.Run(ctx) }()
	return r, func() { cancel(); <-done }
}

func (f *resolverFixture) current() Fleet {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.fleet
}

func cardPlayer(cardID, version string) actor.Snapshot {
	battery := int64(42)
	return actor.Snapshot{Player: actor.Identity{ID: "invented", Name: "Shelf"}, Connection: "online", Playback: "playing",
		CardPresence: "physical", CardID: cardID, CardVersion: version, LastCardID: cardID, LastCardVersion: version,
		Battery: &battery, ObservedAt: 1800000000000}
}

func TestTitleLookupIsSharedAcrossPlayersAndSurvivesResolverRestart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := resolverOptions()
		r, stop := runResolver(t, opts)
		defer stop()
		first := cardPlayer("CardA", "v1")
		second := first
		second.Player.ID = "another"
		snapshots := []actor.Snapshot{first, second}
		r.Update("ready", snapshots, false)
		synctest.Wait()
		for range 20 {
			r.Update("ready", snapshots, false)
		}
		synctest.Wait()
		if f.calls.Load() != 1 || f.repo.writes != 1 || f.current().Titles["CardA"] != "Invented story" {
			t.Fatal("one card generated duplicate lookups or was not resolved")
		}
		if !reflect.DeepEqual(f.current().Players, snapshots) {
			t.Fatal("title lookup modified reading freshness")
		}
		stop()
		restarted, end := runResolver(t, opts)
		defer end()
		historical := actor.Snapshot{Player: first.Player, Connection: "unknown", LastCardID: "CardA", LastCardVersion: "v1"}
		restarted.Update("ready", []actor.Snapshot{historical}, false)
		time.Sleep(6 * time.Minute)
		synctest.Wait()
		if f.calls.Load() != 1 || f.current().Titles["CardA"] != "Invented story" {
			t.Fatal("successful unchanged metadata was polled or lost after restart")
		}
	})
}

func TestVersionChangesRefetchAndPublishLatestTitle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := resolverOptions()
		opts.Fetch = func(context.Context, string) (yoto.CardTitleInfo, error) {
			n := f.calls.Add(1)
			if n == 1 {
				return yoto.CardTitleInfo{Title: "First title", UpdatedAt: "v1"}, nil
			}
			return yoto.CardTitleInfo{Title: "Renamed card", UpdatedAt: "v2"}, nil
		}
		r, stop := runResolver(t, opts)
		defer stop()
		r.Update("ready", []actor.Snapshot{cardPlayer("CardA", "v1")}, false)
		synctest.Wait()
		r.Update("ready", []actor.Snapshot{cardPlayer("CardA", "v2")}, false)
		synctest.Wait()
		if f.calls.Load() != 2 || f.current().Titles["CardA"] != "Renamed card" || f.repo.rows["CardA"].Version != "v2" {
			t.Fatal("changed metadata did not refresh exactly once")
		}
	})
}

func TestMissingMetadataUsesCooldownAndNeverGuessesATitle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := resolverOptions()
		opts.Fetch = func(context.Context, string) (yoto.CardTitleInfo, error) {
			f.calls.Add(1)
			return yoto.CardTitleInfo{}, errors.New("unavailable")
		}
		r, stop := runResolver(t, opts)
		defer stop()
		player := cardPlayer("CardA", "v1")
		player.TrackTitle = "Not the card title"
		r.Update("ready", []actor.Snapshot{player}, false)
		synctest.Wait()
		for range 20 {
			r.Update("ready", []actor.Snapshot{player}, false)
		}
		time.Sleep(RetryAfter - time.Second)
		synctest.Wait()
		if f.calls.Load() != 1 || len(f.current().Titles) != 0 {
			t.Fatal("failure was repeatedly polled or a title was invented")
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if f.calls.Load() != 2 {
			t.Fatal("negative lookup did not recover after cooldown")
		}
		player.CardVersion, player.LastCardVersion = "v2", "v2"
		r.Update("ready", []actor.Snapshot{player}, false)
		synctest.Wait()
		if f.calls.Load() != 3 {
			t.Fatal("new version could not retry a prior miss")
		}
	})
}

func TestUntrustedIDsAlarmsAndUnreadyFleetsDoNotFetch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, opts := resolverOptions()
		r, stop := runResolver(t, opts)
		defer stop()
		alarm := cardPlayer("AlarmA", "v1")
		alarm.CardPresence, alarm.LastCardID = "alarm", ""
		invalid := cardPlayer("https://private.test", "v1")
		r.Update("ready", []actor.Snapshot{alarm, invalid}, false)
		synctest.Wait()
		r.Update("needs_sign_in", []actor.Snapshot{cardPlayer("CardA", "v1")}, true)
		synctest.Wait()
		if f.calls.Load() != 0 || len(f.current().Titles) != 0 || len(f.current().Players) != 0 {
			t.Fatal("alarm, unsafe ID or unready fleet caused a lookup or disclosed data")
		}
	})
}
