package storage

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"

	"modernc.org/sqlite"

	"kitandbard/internal/library"
	"kitandbard/internal/yoto"
)

func countReadSelects(t *testing.T, s *Store, fn func(context.Context) error) int64 {
	t.Helper()
	// Force all reads through a single SQLite connection with an installed authorizer.
	s.tenant.read.SetMaxOpenConns(1)
	s.tenant.read.SetMaxIdleConns(1)
	conn, err := s.tenant.read.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var selects atomic.Int64
	if err := conn.Raw(func(driverConn any) error {
		traced, ok := driverConn.(*tracedConn)
		if !ok {
			t.Fatalf("driver connection is %T", driverConn)
		}
		reg, ok := traced.session.(sqlite.AuthorizerRegisterer)
		if !ok {
			t.Fatalf("driver connection %T does not implement AuthorizerRegisterer", driverConn)
		}
		if err := reg.RegisterAuthorizer(func(action sqlite.AuthorizerActionCode, _, _, _, _ string) sqlite.AuthorizerReturnCode {
			if action == sqlite.AuthSelect {
				selects.Add(1)
			}
			return sqlite.AuthorizerOK
		}); err != nil {
			return err
		}
		return nil
	}); err != nil {
		_ = conn.Close()
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	selects.Store(0)
	if err := fn(t.Context()); err != nil {
		t.Fatal(err)
	}
	return selects.Load()
}

func makePerfLibrary(count int) library.Snapshot {
	cards := make([]yoto.LibraryCard, count)
	for i := range count {
		dur := int64(900)
		cards[i] = yoto.LibraryCard{
			ID:       fmt.Sprintf("perfcard%03d", i),
			Title:    fmt.Sprintf("Perf Story %03d", i),
			Author:   "Fixture Author",
			Kind:     "official",
			Duration: &dur,
		}
	}
	return library.Snapshot{SyncedAt: 1800000000000, Cards: cards}
}

// TestLoadLibraryUsesConstantSQLiteSelectCount proves at the real SQLite engine boundary
// that loading 5 cards and loading 60 cards execute the exact same O(1) number of SELECT
// statements (zero N+1 SQL queries).
func TestLoadLibraryUsesConstantSQLiteSelectCount(t *testing.T) {
	t.Parallel()
	const maxAllowedSelects = 6

	small, err := Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = small.Close(context.Background()) })
	if err := small.SaveLibrary(t.Context(), makePerfLibrary(5)); err != nil {
		t.Fatal(err)
	}
	smallSelects := countReadSelects(t, small, func(ctx context.Context) error {
		snap, err := small.LoadLibrary(ctx)
		if err == nil && len(snap.Cards) != 5 {
			t.Fatalf("loaded %d cards, want 5", len(snap.Cards))
		}
		return err
	})

	large, err := Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = large.Close(context.Background()) })
	if err := large.SaveLibrary(t.Context(), makePerfLibrary(60)); err != nil {
		t.Fatal(err)
	}
	largeSelects := countReadSelects(t, large, func(ctx context.Context) error {
		snap, err := large.LoadLibrary(ctx)
		if err == nil && len(snap.Cards) != 60 {
			t.Fatalf("loaded %d cards, want 60", len(snap.Cards))
		}
		return err
	})

	if smallSelects == 0 || largeSelects != smallSelects || largeSelects > maxAllowedSelects {
		t.Fatalf("SQLite SELECT count regression: 5-card=%d, 60-card=%d (budget <= %d, must be O(1))",
			smallSelects, largeSelects, maxAllowedSelects)
	}
}
