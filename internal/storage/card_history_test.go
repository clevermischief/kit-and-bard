package storage

import (
	"bytes"
	"slices"
	"testing"
	"time"

	"kitandbard/internal/cardhistory"
	"kitandbard/internal/icons"
	"kitandbard/internal/modules"
	"kitandbard/internal/storage/studiodb"
	"kitandbard/internal/studio"
)

func TestHistoryDeduplicatesAndSurvivesRemovalAndBackup(t *testing.T) {
	r := openStudioRuntime(t, t.TempDir(), modules.Studio)
	ctx := t.Context()
	store := r.Studio
	for i, title := range []string{"One", "One", "Two", "One"} {
		body := []byte(`{"card":{"cardId":"book","title":"` + title + `","updatedAt":"ignored"}}`)
		ts := time.UnixMilli(int64(i) + 5)
		if err := store.SaveIndexedCard(ctx, ts, studio.IndexedCard{ID: "book", Title: title, Body: body, UpdatedAt: ts, Editable: true}); err != nil {
			t.Fatal(err)
		}
	}
	assertSharedSnapshots(t, store)
	if err := store.ForgetCard(ctx, "book"); err != nil {
		t.Fatal(err)
	}
	archived, err := store.LibraryCards(ctx)
	if err != nil || len(archived) != 1 || !archived[0].Archived || archived[0].Editable || archived[0].Title != "One" {
		t.Fatal(archived, err)
	}
	dir := t.TempDir()
	files, err := r.Backup(ctx, dir, BackupOptions{})
	if err != nil || !slices.Contains(files, "studio.db") {
		t.Fatal(files, err)
	}
	assertSharedSnapshots(t, openStudioRuntime(t, dir, modules.Studio).Studio)
}
func TestLegacyUndoConversionAndIconPlacements(t *testing.T) {
	s := openStudioRuntime(t, t.TempDir(), modules.Studio).Studio
	ctx := t.Context()
	for i, body := range []string{`{"title":"First"}`, `{"card":{"title":"Second"}}`} {
		if _, err := s.tenant.write.ExecContext(ctx, "INSERT INTO myo_card_versions(card_id,body,saved_at) VALUES (?,?,?)", "book", body, i+10); err != nil {
			t.Fatal(err)
		}
	}
	body := `{"card":{"cardId":"book","title":"Third","content":{"chapters":[{"title":"Moon","display":{"icon16x16":"yoto:#a"},"tracks":[{"title":"Inherit"},{"title":"Same","display":{"icon16x16":"yoto:#a"}},{"title":"Override","display":{"icon16x16":"yoto:#b"}}]}]}}}`
	q := studiodb.New(s.tenant.write)
	if err := q.SaveIndexedMYOCard(ctx, studiodb.SaveIndexedMYOCardParams{CardID: "book", Title: "Third", Body: body, UpdatedAt: 50, IndexedAt: 60, Editable: 1}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := migrateCardHistory(ctx, s.tenant); err != nil {
			t.Fatal(err)
		}
	}
	history, err := s.Editions(ctx, "book")
	if err != nil || len(history) != 3 || history[2].Title != "First" || history[1].Source != "legacy" || history[0].Title != "Third" {
		t.Fatal(history, err)
	}
	old, err := q.LegacyUndoHistory(ctx)
	if err != nil || len(old) != 0 {
		t.Fatal(old, err)
	}
	checkCurrentPlacements(t, s)
}

func assertSharedSnapshots(t *testing.T, s *Store) {
	ctx := t.Context()
	t.Helper()
	rows, err := s.Editions(ctx, "book")
	if err != nil || len(rows) != 3 || rows[0].Digest != rows[2].Digest || rows[2].Source != "baseline" || rows[1].Source != "sync" {
		t.Fatal(rows, err)
	}
	a, err := s.Edition(ctx, "book", 2)
	if err != nil || !bytes.Equal(a, []byte(`{"title":"Two"}`)) {
		t.Fatal(string(a), err)
	}
	z1, _ := cardhistory.Compress(a)
	z2, _ := cardhistory.Compress([]byte(`{"title":"One"}`))
	size, err := s.HistoryBytes(ctx)
	if err != nil || size != int64(len(z1)+len(z2)) {
		t.Fatal(size, err)
	}

}

func checkCurrentPlacements(t *testing.T, s *Store) {
	t.Helper()
	ctx := t.Context()
	placements, err := s.OwnIconPlacements(ctx)
	uses := icons.Merge(placements)
	if err != nil || len(uses) != 2 || uses[0].Count != 1 || uses[1].Count != 1 {
		t.Fatal(uses, err)
	}
	if err = s.ForgetCard(ctx, "book"); err != nil {
		t.Fatal(err)
	}
	placements, err = s.OwnIconPlacements(ctx)
	if err != nil || len(placements) != 0 {
		t.Fatal(placements, err)
	}
}
