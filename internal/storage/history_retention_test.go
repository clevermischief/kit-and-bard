package storage

import (
	"errors"
	"log/slog"
	"testing"
	"time"

	"kitandbard/internal/history"
	"kitandbard/internal/players"
)

func retentionCollector(t *testing.T, store *Store, fallback int) *history.Service {
	t.Helper()
	service, err := history.New(t.Context(), store, "retention", slog.New(slog.DiscardHandler), history.Options{
		Now: func() time.Time { return time.Unix(1800000000, 0) }, RetentionDays: fallback, RetentionStore: store,
	})
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func TestRetentionPersistsAcrossReopenAndResetUsesNewFallback(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store, err := Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	service := retentionCollector(t, store, 100)
	policy := service.Retention()
	if policy.Days != 100 || policy.Source != "fallback" {
		t.Fatal(policy)
	}
	policy, err = service.ConfigureRetention(t.Context(), history.RetentionChange{Days: 200, Expected: policy})
	if err != nil || policy.Source != "settings" {
		t.Fatal(policy, err)
	}
	if err := store.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	store = openTestStore(t, root)
	service = retentionCollector(t, store, 150)
	policy = service.Retention()
	if policy.Days != 200 || policy.FallbackDays != 150 {
		t.Fatal(policy)
	}
	reset := history.RetentionChange{Expected: policy}
	if _, err := service.ConfigureRetention(t.Context(), reset); !errors.Is(err, history.ErrRetentionConfirmation) {
		t.Fatal(err)
	}
	reset.ConfirmShortening = true
	if policy, err = service.ConfigureRetention(t.Context(), reset); err != nil || policy.Days != 150 || policy.Source != "fallback" {
		t.Fatal(policy, err)
	}
	if days, err := store.HistoryRetention(t.Context()); err != nil || days != 0 {
		t.Fatal(days, err)
	}
}

func TestRetentionConfirmationAndCutoffIncludesHiddenPlayers(t *testing.T) {
	t.Parallel()
	store := openTestStore(t, t.TempDir())
	if err := store.SavePlayerSnapshots(t.Context(), []players.Record{savedPlayer("a"), savedPlayer("b")}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.PutPlayerPreferences(t.Context(), players.Change{Revision: 1, Players: []players.Preference{{ID: "a"}, {ID: "b", Hidden: true}}}); err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1800000000, 0)
	cutoff := now.Add(-30 * 24 * time.Hour).UnixMilli()
	entries := []history.Entry{
		{ID: "old", PlayerID: "a", StartedAt: cutoff - 200, EndedAt: cutoff - 1},
		{ID: "hidden", PlayerID: "b", StartedAt: cutoff - 200, EndedAt: cutoff - 1},
		{ID: "boundary", PlayerID: "a", StartedAt: cutoff - 200, EndedAt: cutoff},
	}
	if err := store.SaveHistory(t.Context(), entries, 0); err != nil {
		t.Fatal(err)
	}
	service := retentionCollector(t, store, 365)
	if err := service.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	change := history.RetentionChange{Days: 30, Expected: service.Retention()}
	if _, err := service.ConfigureRetention(t.Context(), change); !errors.Is(err, history.ErrRetentionConfirmation) {
		t.Fatal(err)
	}
	page, err := reportReader(store).History(t.Context(), history.Filter{To: now.UnixMilli()})
	if err != nil || len(page.Entries) != 2 {
		t.Fatal(page, err)
	} // Two visible plays; nothing is recorded for the restart.
	change.ConfirmShortening = true
	if _, err := service.ConfigureRetention(t.Context(), change); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ConfigureRetention(t.Context(), change); !errors.Is(err, history.ErrRetentionConflict) {
		t.Fatal(err)
	}
	if err := service.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	assertRetentionCutoff(t, store, now)
}

func assertRetentionCutoff(t *testing.T, store *Store, now time.Time) {
	t.Helper()
	if _, err := store.PutPlayerPreferences(t.Context(), players.Change{Revision: 2, Players: []players.Preference{{ID: "a"}, {ID: "b"}}}); err != nil {
		t.Fatal(err)
	}
	page, err := reportReader(store).History(t.Context(), history.Filter{To: now.UnixMilli() + 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range page.Entries {
		if entry.ID == "old" || entry.ID == "hidden" {
			t.Fatal("old history survived", page)
		}
	}
	foundBoundary := false
	for _, entry := range page.Entries {
		foundBoundary = foundBoundary || entry.ID == "boundary"
	}
	if !foundBoundary {
		t.Fatal("cutoff boundary was deleted")
	}
}

func TestRetentionRejectsInvalidStoredValues(t *testing.T) {
	t.Parallel()
	store := openTestStore(t, t.TempDir())
	for _, raw := range []string{"null", "0", "3651", "1.5", `"30"`} {
		if err := store.PutSetting(t.Context(), "history.retention_days", []byte(raw)); err != nil {
			t.Fatal(err)
		}
		if _, err := store.HistoryRetention(t.Context()); !errors.Is(err, history.ErrRetentionInvalid) {
			t.Fatal(raw, err)
		}
	}
}
