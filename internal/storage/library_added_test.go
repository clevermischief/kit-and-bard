package storage

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"kitandbard/internal/library"
	"kitandbard/internal/yoto"
)

func TestLibraryAddedIsStableAcrossSyncs(t *testing.T) {
	t.Parallel()
	t.Run("combined", func(t *testing.T) {
		checkLibraryAddedSyncs(t, openTestStore(t, t.TempDir()))
	})
	t.Run("separated", func(t *testing.T) {
		_, runtime := activatedRuntimeFixture(t)
		checkLibraryAddedSyncs(t, runtime.PlayerLibrary())
	})
}

func checkLibraryAddedSyncs(t *testing.T, repo library.Repository) {
	t.Helper()
	var cards []yoto.LibraryCard
	var now time.Time
	service, err := library.New(library.Options{
		Repository: repo, AccountVersion: func() uint64 { return 1 }, Now: func() time.Time { return now },
		Fetch: func(context.Context) ([]yoto.LibraryCard, error) { return cards, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		seen, added, created, changed, want int64 // synthetic minutes, zero means missing
	}{
		{100, 0, 0, 0, 100},      // First successful sighting. An earlier Last played is irrelevant.
		{200, 190, 80, 150, 80},  // The family entry supplies an earlier date.
		{300, 250, 230, 40, 40},  // An older edit wins.
		{400, 390, 390, 395, 40}, // A later edit is visible as Changed, while Added holds.
		{500, 0, 0, 0, 40},       // Missing upstream dates cannot erase the evidence.
		{600, 0, 0, 0, 0},        // A successful sync confirms removal.
		{700, 680, 0, 690, 680},  // A re-add starts a new membership.
	} {
		now = time.UnixMilli(step.seen * time.Minute.Milliseconds())
		cards = nil
		if step.want != 0 {
			cards = []yoto.LibraryCard{{ID: "Story", Title: "Story", Kind: "official",
				AddedAt: minuteDate(step.added), FamilyEntryCreatedAt: minuteDate(step.created),
				ChangedAt: minuteDate(step.changed), PlayedAt: minuteDate(1)}}
		}
		view, err := service.Sync(t.Context())
		if err != nil || len(view.Cards) != len(cards) {
			t.Fatalf("sync %d: cards=%d err=%v", step.seen, len(view.Cards), err)
		}
		if step.want == 0 {
			continue
		}
		c := view.Cards[0]
		if c.AddedAt == nil || *c.AddedAt != *minuteDate(step.want) ||
			(c.ChangedAt == nil) != (step.changed == 0) || c.ChangedAt != nil && *c.ChangedAt != *minuteDate(step.changed) {
			t.Fatalf("sync %d lost the expected Added or Changed date", step.seen)
		}
	}
}

func minuteDate(minutes int64) *int64 {
	if minutes == 0 {
		return nil
	}
	ms := minutes * time.Minute.Milliseconds()
	return &ms
}

func TestLibraryAddedUpgradeUsesExistingEvidence(t *testing.T) {
	t.Parallel()
	t.Run("combined", func(t *testing.T) { checkLibraryAddedUpgrade(t, "tenant", 35) })
	t.Run("separated", func(t *testing.T) { checkLibraryAddedUpgrade(t, "library", 6) })
}

func checkLibraryAddedUpgrade(t *testing.T, owner string, version int) {
	t.Helper()
	steps, err := loadMigrations(owner)
	if err != nil {
		t.Fatal(err)
	}
	db, err := openDatabase(t.Context(), filepath.Join(t.TempDir(), "previous.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.close(context.Background()) })
	for _, step := range steps[:version-1] {
		if err := applyMigration(t.Context(), db.write, step); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.write.ExecContext(t.Context(), testSQL(t, "library_added_upgrade.sql")); err != nil {
		t.Fatal(err)
	}
	if err := applyMigration(t.Context(), db.write, steps[version-1]); err != nil {
		t.Fatal(err)
	}
	s := &Store{tenant: db, owner: owner}
	view, err := s.LoadLibrary(t.Context())
	want := map[string]int64{"Added": 90, "Changed": 40, "FirstSeen": 80, "Legacy": 500}
	if err != nil || len(view.Cards) != len(want) {
		t.Fatalf("migrated cards=%d err=%v", len(view.Cards), err)
	}
	for _, c := range view.Cards {
		if c.AddedAt == nil || *c.AddedAt != want[c.ID] {
			t.Errorf("incorrect migrated date for %s", c.ID)
		}
	}
}

func TestLibraryAddedEstimateKeepsGiftMembershipDate(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	ctx := t.Context()
	saveGiftSnapshot(ctx, t, s, 100)
	reported, edited := int64(300), int64(50)
	card := yoto.LibraryCard{ID: "Gift", Title: "Gift", Kind: "official", AddedAt: &reported, ChangedAt: &edited}
	saveGiftSnapshot(ctx, t, s, 400, card)
	view, err := s.LoadLibrary(ctx)
	if err != nil || len(view.Cards) != 1 || view.Cards[0].AddedAt == nil || *view.Cards[0].AddedAt != edited {
		t.Fatalf("expected the old edit to supply the Library date: %v", err)
	}
	gift := view.Gifts[card.ID]
	if !gift.Held || gift.ReportedAddedAt == nil || *gift.ReportedAddedAt != reported {
		t.Fatal("gift review lost the reported family addition")
	}
	if released, err := s.ReleasePlayedGifts(ctx, map[string]int64{card.ID: 200}); err != nil || released {
		t.Fatalf("play before the reported addition released the gift: %v", err)
	}
	if released, err := s.ReleasePlayedGifts(ctx, map[string]int64{card.ID: 310}); err != nil || !released {
		t.Fatalf("play after the reported addition failed to release the gift: %v", err)
	}
}
