package storage

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"kitandbard/internal/library"
	"kitandbard/internal/modules"
	"kitandbard/internal/yoto"
)

func TestGiftQuarantineMigrationAndMembership(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s := previousVersionStore(t, root)
	ctx := t.Context()
	steps, err := loadMigrations("tenant")
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(root, "backups", "pre-migration")
	if err := migrate(ctx, s.tenant.write, steps[:24], backup, "tenant"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.tenant.write.ExecContext(ctx, testSQL(t, "library_v7.sql")); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, s.tenant.write, steps, backup, "tenant"); err != nil {
		t.Fatal(err)
	}
	base, err := s.LoadLibrary(ctx)
	if err != nil || !base.QuarantineEnabled || len(base.Cards) == 0 || len(base.Gifts) != 0 {
		t.Fatalf("expected the existing library to remain visible after upgrade: %v", err)
	}
	assertGiftMembership(t, s, base.SyncedAt)
}

func assertGiftMembership(t *testing.T, s *Store, at int64) {
	t.Helper()
	ctx := t.Context()
	added := yoto.LibraryCard{ID: "Gift", Title: "Surprise", Kind: "official"}
	saveGiftSnapshot(ctx, t, s, at+100, added)
	first := giftMembership(ctx, t, s)
	if !first.Held || !first.Addition || first.FirstSeen != at+100 {
		t.Fatal("first addition was not held and dated")
	}
	if _, err := s.ReleasePlayedGifts(ctx, map[string]int64{"Gift": at}); err != nil {
		t.Fatal(err)
	}
	if !giftMembership(ctx, t, s).Held {
		t.Fatal("pre-membership play released gift")
	}
	if _, err := s.ReleasePlayedGifts(ctx, map[string]int64{"Gift": at + 50}); err != nil {
		t.Fatal(err)
	}
	saveGiftSnapshot(ctx, t, s, at+200, added)
	if current := giftMembership(ctx, t, s); current.Held || current.FirstSeen != first.FirstSeen {
		t.Fatal("re-sync lost an observed release")
	}
	saveGiftSnapshot(ctx, t, s, at+300)
	saveGiftSnapshot(ctx, t, s, at+400, added)
	if err := s.ReleaseGifts(ctx, []library.GiftRef{{ID: "Gift", FirstSeen: first.FirstSeen}}); !errors.Is(err, library.ErrCardMissing) {
		t.Fatalf("stale review release: %v", err)
	}
	second := giftMembership(ctx, t, s)
	if !second.Held || second.FirstSeen != at+400 {
		t.Fatal("re-added gift inherited a prior release")
	}
}

func saveGiftSnapshot(ctx context.Context, t *testing.T, s *Store, at int64, cards ...yoto.LibraryCard) {
	t.Helper()
	if err := s.SaveLibrary(ctx, library.Snapshot{SyncedAt: at, Cards: cards}); err != nil {
		t.Fatal(err)
	}
}

func giftMembership(ctx context.Context, t *testing.T, s *Store) library.GiftMembership {
	t.Helper()
	snapshot, err := s.LoadLibrary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return snapshot.Gifts["Gift"]
}

func TestManualGiftHoldIgnoresEarlierPlayback(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	ctx := t.Context()
	saveGiftSnapshot(ctx, t, s, 100, yoto.LibraryCard{ID: "Gift", Title: "Present", Kind: "official"})
	gifts := []library.GiftRef{{ID: "Gift", FirstSeen: 100}}
	if giftMembership(ctx, t, s).Held {
		t.Fatal("first sync hid an existing card")
	}
	if err := s.HoldGifts(ctx, gifts, 300); err != nil {
		t.Fatal(err)
	}
	if !giftMembership(ctx, t, s).Held {
		t.Fatal("a parent can still embargo a baseline card")
	}
	if changed, err := s.ReleasePlayedGifts(ctx, map[string]int64{"Gift": 299}); err != nil || changed {
		t.Fatalf("earlier play released a manually held gift: %v", err)
	}
	if changed, err := s.ReleasePlayedGifts(ctx, map[string]int64{"Gift": 301}); err != nil || !changed {
		t.Fatalf("later confirmed play did not release a held gift: %v", err)
	}
}

func TestFirstSyncEstablishesEmbargoBaseline(t *testing.T) {
	t.Parallel()
	for _, layout := range []string{"combined", "library"} {
		t.Run(layout, func(t *testing.T) {
			var s *Store
			if layout == "library" {
				s = openStudioRuntime(t, t.TempDir(), modules.Studio).Library
			} else {
				s = openTestStore(t, t.TempDir())
			}
			existing := yoto.LibraryCard{ID: "Old", Title: "Old", Kind: "myo"}
			added := yoto.LibraryCard{ID: "Gift", Title: "Gift", Kind: "official"}
			if err := s.SaveLibrary(t.Context(), library.Snapshot{SyncedAt: 50, Cards: []yoto.LibraryCard{existing, existing}}); err == nil {
				t.Fatal("invalid first sync succeeded")
			}
			saveGiftSnapshot(t.Context(), t, s, 100, existing)
			saveGiftSnapshot(t.Context(), t, s, 200, existing, added)
			view, err := s.LoadLibrary(t.Context())
			if err != nil || len(view.Cards) != 2 || len(view.Gifts) != 1 || !view.Gifts["Gift"].Held || !view.Gifts["Gift"].Addition {
				t.Fatalf("only post-baseline additions should be held: %v, %v", view.Gifts, err)
			}
		})
	}
}

func TestEmptyFirstSyncEstablishesEmbargoBaseline(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	saveGiftSnapshot(t.Context(), t, s, 100)
	saveGiftSnapshot(t.Context(), t, s, 200, yoto.LibraryCard{ID: "Gift", Title: "First card", Kind: "official"})
	first := giftMembership(t.Context(), t, s)
	if !first.Held || !first.Addition {
		t.Fatal("the first addition after a successfully synced empty library should be held")
	}
}

func TestEmbargoRulesAreFixedAtAdditionAndSurvivePlayback(t *testing.T) {
	t.Parallel()
	for _, layout := range []string{"combined", "library"} {
		t.Run(layout, func(t *testing.T) {
			var s *Store
			if layout == "library" {
				s = openStudioRuntime(t, t.TempDir(), modules.Studio).Library
			} else {
				s = openTestStore(t, t.TempDir())
			}
			exerciseEmbargoRules(t, s)
		})
	}
}

func exerciseEmbargoRules(t *testing.T, s *Store) {
	ctx := t.Context()
	old := yoto.LibraryCard{ID: "Old", Title: "Existing", Kind: "official"}
	gift := yoto.LibraryCard{ID: "Gift", Title: "Gift", Kind: "official"}
	made := yoto.LibraryCard{ID: "Made", Title: "Gift recording", Kind: "myo"}
	saveGiftSnapshot(ctx, t, s, 100, old)
	saveGiftSnapshot(ctx, t, s, 200, old, gift, made)
	view, err := s.LoadLibrary(ctx)
	if err != nil || view.Gifts["Made"].Held || !view.Gifts["Gift"].Held || view.Gifts["Old"].Held {
		t.Fatal("catalog default", err)
	}
	if err := s.SaveEmbargoPolicy(ctx, library.EmbargoPolicy{Scope: "myo", Release: "delay", Days: 2}); err != nil {
		t.Fatal(err)
	}
	dated := yoto.LibraryCard{ID: "Dated", Title: "Later", Kind: "myo", AddedAt: batteryValue(int64(250))}
	saveGiftSnapshot(ctx, t, s, 300, old, gift, made, dated)
	assertPreloadAndDeadline(t, s)
}

func assertPreloadAndDeadline(t *testing.T, s *Store) {
	t.Helper()
	ctx := t.Context()
	ref := library.GiftRef{ID: "Made", FirstSeen: 200}
	if err := s.SetCardEmbargo(ctx, ref, -2, -1, 301); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCardEmbargo(ctx, ref, -2, 0, 302); !errors.Is(err, library.ErrCardMissing) {
		t.Fatal("stale editor overwrote a hold", err)
	}
	if _, err := s.ReleasePlayedGifts(ctx, map[string]int64{"Gift": 350, "Made": 350, "Dated": 350}); err != nil {
		t.Fatal(err)
	}
	due := int64(250 + 2*86400000)
	if err := s.ExpireEmbargoes(ctx, due-1); err != nil {
		t.Fatal(err)
	}
	view, err := s.LoadLibrary(ctx)
	if err != nil || view.Gifts["Gift"].Held || !view.Gifts["Made"].Held || !view.Gifts["Dated"].Held || view.Gifts["Dated"].RevealAt != due {
		t.Fatal("play or early expiry changed a protected gift", err)
	}
	if err := s.ExpireEmbargoes(ctx, due); err != nil {
		t.Fatal(err)
	}
	view, err = s.LoadLibrary(ctx)
	if err != nil || view.Gifts["Dated"].Held || !view.Gifts["Made"].Held {
		t.Fatal("scheduled reveal", err)
	}
}
