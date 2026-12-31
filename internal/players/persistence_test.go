package players_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/players"
)

type gatedRepository struct {
	players.Repository
	entered chan struct{}
	release chan struct{}
	writes  atomic.Int32
}

func (r *gatedRepository) SavePlayerSnapshots(ctx context.Context, records []players.Record) error {
	r.writes.Add(1)
	select {
	case r.entered <- struct{}{}:
	default:
	}
	select {
	case <-r.release:
		return r.Repository.SavePlayerSnapshots(ctx, records)
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestSlowDiskCannotBlockActorUpdatesAndFailedSaveRetainsLatest(t *testing.T) {
	store, _ := database(t, t.TempDir())
	repository := &gatedRepository{Repository: store, entered: make(chan struct{}, 1), release: make(chan struct{})}
	service, fleet := source(t, repository)
	service.Update("ready", []actor.Snapshot{snapshot("a")})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- service.Flush(ctx) }()
	select {
	case <-repository.entered:
	case <-time.After(time.Second):
		t.Fatal("persistence did not start")
	}
	newer := snapshot("a")
	battery := int64(73)
	newer.Battery = &battery
	service.Update("ready", []actor.Snapshot{newer})
	if *fleet.snapshots()[0].Battery != 73 {
		t.Fatal("slow disk blocked live projections")
	}
	cancel()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatal("disk wait did not honor cancellation")
	}
	close(repository.release)
	if err := service.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	collection, err := store.LoadPlayers(t.Context())
	if err != nil || *collection.Players[0].Battery != 73 {
		t.Fatal("retry lost the newer reading")
	}
	service.Update("ready", []actor.Snapshot{newer})
	if err := service.Flush(t.Context()); err != nil || repository.writes.Load() != 2 {
		t.Fatal("unchanged projection caused another snapshot write")
	}
}

func TestCoalescingAndShutdownFlushUseLatestOwnedValues(t *testing.T) {
	store, _ := database(t, t.TempDir())
	gate := make(chan struct{})
	close(gate)
	repository := &gatedRepository{Repository: store, entered: make(chan struct{}, 1), release: gate}
	service, _ := source(t, repository)
	for i := int64(0); i < 20; i++ {
		reading := snapshot("a")
		reading.Battery = &i
		service.Update("ready", []actor.Snapshot{reading})
	}
	if repository.writes.Load() != 0 {
		t.Fatal("actor path performed disk I/O")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	service.Run(ctx)
	final, stop := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer stop()
	if err := service.Flush(final); err != nil {
		t.Fatal(err)
	}
	collection, err := store.LoadPlayers(t.Context())
	if err != nil || repository.writes.Load() != 1 || *collection.Players[0].Battery != 19 {
		t.Fatal("shutdown did not coalesce and flush the latest reading")
	}
}
