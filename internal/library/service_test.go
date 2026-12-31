package library

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

type memoryLibrary struct {
	mu       sync.Mutex
	snapshot Snapshot
	writes   int
}

func (m *memoryLibrary) LoadLibrary(context.Context) (Snapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snapshot, nil
}
func (m *memoryLibrary) SaveLibrary(_ context.Context, snapshot Snapshot) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.snapshot = snapshot
	m.writes++
	return nil
}

func TestSyncSerializesThrottlesAndPreservesCacheOnFailure(t *testing.T) {
	at := time.Unix(1800000000, 0)
	var version atomic.Uint64
	repo := &memoryLibrary{snapshot: Snapshot{SyncedAt: 123, Cards: []yoto.LibraryCard{{ID: "A", Title: "Old"}}}}
	started, release := make(chan struct{}), make(chan struct{})
	s, err := New(Options{Repository: repo, AccountVersion: version.Load, Now: func() time.Time { return at }, Fetch: func(ctx context.Context) ([]yoto.LibraryCard, error) {
		close(started)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-release:
			return nil, errors.New("private upstream body")
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := s.Sync(t.Context()); done <- err }()
	<-started
	if _, err := s.Sync(t.Context()); !errors.Is(err, ErrBusy) {
		t.Fatal("duplicate sync was admitted")
	}
	close(release)
	if err := <-done; err == nil {
		t.Fatal("failure became success")
	}
	if _, err := s.Sync(t.Context()); !errors.Is(err, ErrCooldown) {
		t.Fatal("failed sync bypassed cooldown")
	}
	snapshot, err := s.Current(t.Context())
	if err != nil || snapshot.SyncedAt != 123 || repo.writes != 0 {
		t.Fatal("failed sync destroyed cached library")
	}
	version.Add(1)
	snapshot, err = s.Current(t.Context())
	if err != nil || len(snapshot.Cards) != 0 || snapshot.SyncedAt != 0 {
		t.Fatal("reauthorization exposed unreconciled cache")
	}
}

func TestSyncCancellationAndAccountChangeDoNotCommit(t *testing.T) {
	for _, cancelWork := range []bool{true, false} {
		var version atomic.Uint64
		repo := &memoryLibrary{}
		ctx, cancel := context.WithCancel(t.Context())
		s, err := New(Options{Repository: repo, AccountVersion: version.Load, Now: func() time.Time { return time.Unix(1800000000, 0) }, Fetch: func(ctx context.Context) ([]yoto.LibraryCard, error) {
			if cancelWork {
				cancel()
				return nil, ctx.Err()
			}
			version.Add(1)
			return []yoto.LibraryCard{{ID: "A", Title: "New"}}, nil
		}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Sync(ctx); err == nil || repo.writes != 0 {
			t.Fatal("uncertain request committed")
		}
		cancel()
	}
}

func TestConfirmedCardRefreshesRecentSnapshot(t *testing.T) {
	repo := &memoryLibrary{}
	cards := []yoto.LibraryCard{{ID: "old"}}
	s, err := New(Options{Repository: repo, AccountVersion: func() uint64 { return 1 }, Now: func() time.Time { return time.Unix(100, 0) }, Fetch: func(context.Context) ([]yoto.LibraryCard, error) { return cards, nil }})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	cards = append(cards, yoto.LibraryCard{ID: "new", Title: "Moon story"})
	if err = s.SyncPublished(t.Context(), []string{"new"}); err != nil || len(repo.snapshot.Cards) != 2 {
		t.Fatalf("recent snapshot was not refreshed: %v", err)
	}
	if _, err = s.Sync(t.Context()); !errors.Is(err, ErrCooldown) {
		t.Fatalf("manual cooldown lost: %v", err)
	}
	if err = s.SyncPublished(t.Context(), []string{"missing"}); err == nil {
		t.Fatal("provider has not listed the new card yet")
	}
}
