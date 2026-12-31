package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"kitandbard/internal/library"
	"kitandbard/internal/modules"
	"kitandbard/internal/yoto"
)

type countingLibraryRepo struct {
	inner library.Repository
	loads atomic.Int64
}

func (c *countingLibraryRepo) LoadLibrary(ctx context.Context) (library.Snapshot, error) {
	c.loads.Add(1)
	return c.inner.LoadLibrary(ctx)
}

func (c *countingLibraryRepo) SaveLibrary(ctx context.Context, snap library.Snapshot) error {
	return c.inner.SaveLibrary(ctx, snap)
}

func makeSyntheticCards(count int) []yoto.LibraryCard {
	cards := make([]yoto.LibraryCard, count)
	for i := range count {
		dur := int64(1200)
		cards[i] = yoto.LibraryCard{
			ID:       fmt.Sprintf("card%03d", i),
			Title:    fmt.Sprintf("Invented Story %03d", i),
			Author:   "Fixture Author",
			Kind:     "official",
			Duration: &dur,
		}
	}
	return cards
}

func newPerfServer(t *testing.T, cardCount int) (*accountFixture, *countingLibraryRepo) {
	t.Helper()
	f := testAccounts(t, "none", "http://example.com")
	if err := f.vault.Put(t.Context(), time.Unix(1800000000, 0), yoto.Token{
		AccessToken: "fake-access", RefreshToken: "fake-refresh", Expiry: time.Unix(1800003600, 0),
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.SaveLibrary(t.Context(), library.Snapshot{
		SyncedAt: 1800000000000,
		Cards:    makeSyntheticCards(cardCount),
	}); err != nil {
		t.Fatal(err)
	}
	repo := &countingLibraryRepo{inner: f.store}
	lib, err := library.New(library.Options{
		Repository:     repo,
		Annotations:    f.store,
		Fetch:          func(context.Context) ([]yoto.LibraryCard, error) { return nil, nil },
		Ready:          func(context.Context) bool { return true },
		AccountVersion: func() uint64 { return 1 },
		Now:            time.Now,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.srv, err = New(Options{
		Logger:   slog.New(slog.DiscardHandler),
		Web:      builtApp(),
		Security: SecurityOptions{PublicURL: "http://example.com"},
		Accounts: &AccountOptions{
			Modules:      modules.Players,
			AuthMode:     "none",
			Local:        f.local,
			Vault:        f.vault,
			CheckStorage: f.store.Check,
			Now:          time.Now,
			Random:       strings.NewReader("unused"),
			Library:      lib,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return f, repo
}

// TestHotPathReadLatencyAndZeroNPlusOne verifies the backend service profile budgets:
// local read hot paths stay within p95 <= 50 ms and bounded payload sizes, and
// GET /api/v1/library executes O(1) repository loads regardless of card count.
func TestHotPathReadLatencyAndZeroNPlusOne(t *testing.T) {
	const (
		samples   = 25
		p95Budget = speedBudgetFactor * 50 * time.Millisecond
		// Representative large library size (326+ covers).
		householdCards = 400
	)

	// 1. Verify O(1) query scaling (5 cards vs. a household's worth) on GET /api/v1/library.
	smallFixture, smallRepo := newPerfServer(t, 5)
	smallRepo.loads.Store(0)
	if w := smallFixture.request(t, http.MethodGet, "/api/v1/library", ""); w.Code != http.StatusOK {
		t.Fatalf("small library GET = %d", w.Code)
	}
	smallLoads := smallRepo.loads.Load()

	largeFixture, largeRepo := newPerfServer(t, householdCards)
	largeRepo.loads.Store(0)
	w := largeFixture.request(t, http.MethodGet, "/api/v1/library", "")
	if w.Code != http.StatusOK {
		t.Fatalf("large library GET = %d", w.Code)
	}
	var view LibraryView
	if err := json.Unmarshal(w.Body.Bytes(), &view); err != nil || len(view.Cards) != householdCards {
		t.Fatalf("expected %d cards, got %d (err=%v)", householdCards, len(view.Cards), err)
	}
	largeLoads := largeRepo.loads.Load()
	if largeLoads == 0 || largeLoads != smallLoads {
		t.Fatalf("N+1 regression on /api/v1/library: 5-card loads=%d, %d-card loads=%d", smallLoads, householdCards, largeLoads)
	}

	// 2. Verify p95 <= 50 ms and explicit payload-size budgets on local read hot paths.
	assertHotPathBudgets(t, largeFixture, householdCards, samples, p95Budget)
}

func assertHotPathBudgets(t *testing.T, fixture *accountFixture, cards, samples int, p95Budget time.Duration) {
	t.Helper()
	budgets := []struct {
		route    string
		maxBytes int
	}{
		{"/healthz", 64},
		{"/readyz", 128},
		{"/api/v1/players", 4 * 1024},
		{"/api/v1/library", cards * 546}, // bytes per card, unchanged from 32 KiB for 60 cards
	}
	for _, b := range budgets {
		durations := make([]time.Duration, 0, samples)
		for range samples {
			start := time.Now()
			rec := fixture.request(t, http.MethodGet, b.route, "")
			elapsed := time.Since(start)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s returned %d", b.route, rec.Code)
			}
			if got := rec.Body.Len(); got == 0 || got > b.maxBytes {
				t.Fatalf("%s payload size = %d bytes, want 1..%d bytes", b.route, got, b.maxBytes)
			}
			durations = append(durations, elapsed)
		}
		slices.Sort(durations)
		p95 := durations[(len(durations)*95)/100]
		t.Logf("%s with %d cards: p95 %v", b.route, cards, p95)
		if p95 > p95Budget {
			t.Errorf("%s p95 = %v, exceeds budget %v", b.route, p95, p95Budget)
		}
	}
}
