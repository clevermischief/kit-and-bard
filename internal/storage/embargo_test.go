package storage

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"kitandbard/internal/library"
	"kitandbard/internal/yoto"
)

func TestEmbargoMigrationPreservesExistingChoices(t *testing.T) {
	t.Parallel()
	for _, owner := range []string{"tenant", "library"} {
		t.Run(owner, func(t *testing.T) {
			checkEmbargoMigration(t, owner)
		})
	}
}

func checkEmbargoMigration(t *testing.T, owner string) {
	t.Helper()
	root := t.TempDir()
	db := openCardOwner(t, root, owner)
	steps, err := loadMigrations(owner)
	if err != nil {
		t.Fatal(err)
	}
	backups := filepath.Join(root, "backups")
	if err := migrate(t.Context(), db.write, steps[:len(steps)-1], backups, owner); err != nil {
		t.Fatal(err)
	}
	if _, err := db.write.ExecContext(t.Context(), testSQL(t, "embargo_before_rules.sql")); err != nil {
		t.Fatal(err)
	}
	if err := migrate(t.Context(), db.write, steps, backups, owner); err != nil {
		t.Fatal(err)
	}
	s := &Store{tenant: db, owner: owner}
	snap, err := s.LoadLibrary(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if snap.EmbargoPolicy.Scope != "official" || snap.EmbargoPolicy.Release != "play" || len(snap.Cards) != 4 || snap.Gifts["Baseline"].Held || snap.Gifts["Released"].Held || !snap.Gifts["Held"].Held || !snap.Gifts["New"].Held {
		t.Fatal("upgrade changed pre-existing memberships or initialized the wrong defaults")
	}
}

func TestEmbargoRevealsOnReadAfterRestart(t *testing.T) {
	t.Parallel()
	store := openTestStore(t, t.TempDir())
	clock := time.UnixMilli(100)
	saveGiftSnapshot(t.Context(), t, store, 100)
	card := yoto.LibraryCard{ID: "Gift", Title: "Gift", Kind: "myo"}
	saveGiftSnapshot(t.Context(), t, store, 200, card)
	if err := store.SetCardEmbargo(t.Context(), library.GiftRef{ID: "Gift", FirstSeen: 200}, -2, 400, 250); err != nil {
		t.Fatal(err)
	}
	service, err := library.New(library.Options{Repository: store, Quarantine: store, Embargo: store, Now: func() time.Time { return clock }, AccountVersion: func() uint64 { return 1 }, Fetch: func(context.Context) ([]yoto.LibraryCard, error) { t.Fatal("unexpected sync"); return nil, nil }})
	if err != nil {
		t.Fatal(err)
	}
	clock = time.UnixMilli(399)
	view, err := service.Current(t.Context())
	if err != nil || len(view.Cards) != 0 || !service.GiftHidden("Gift") {
		t.Fatal("early reveal", err)
	}
	clock = time.UnixMilli(400)
	view, err = service.Current(t.Context())
	if err != nil || len(view.Held) != 0 || len(view.Cards) != 1 || service.GiftHidden("Gift") || giftMembership(t.Context(), t, store).Held {
		t.Fatal("deadline failed to release durably", err)
	}
}
