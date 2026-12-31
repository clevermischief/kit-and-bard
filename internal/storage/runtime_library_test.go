package storage

import (
	"context"
	"strings"
	"testing"

	"kitandbard/internal/library"
	"kitandbard/internal/storage/librarydb"
	"kitandbard/internal/yoto"
)

func TestRuntimeLibraryKeepsUsageOnlyInPlayers(t *testing.T) {
	t.Parallel()
	_, r := activatedRuntimeFixture(t)
	r.Library.tenant.read.SetMaxOpenConns(1)
	r.Players.tenant.read.SetMaxOpenConns(1)
	p := r.PlayerLibrary()
	initial, err := p.LoadLibrary(t.Context())
	if err != nil || len(initial.Cards) != 2 || initial.Cards[0].PlayedAt == nil || *initial.Cards[0].PlayedAt != 333333 {
		t.Fatal("cutover usage lost", err)
	}
	for i := range initial.Cards {
		initial.Cards[i].CoverURL = ""
	}
	initial.Cards[0].Title = "Updated story"
	initial.Cards[0].PlayedAt = batteryValue(int64(999999))
	initial.SyncedAt = 1800000001000
	if err := p.SaveLibrary(t.Context(), initial); err != nil {
		t.Fatal(err)
	}
	assertLibraryUsageSeparation(t, r, initial.Cards[0])
	annotation, err := r.Library.Annotation(t.Context(), "CardA")
	if err != nil || annotation.Notes != "A note <&> \"quote\"" || !annotation.Pinned {
		t.Fatal("sync lost preferences", err)
	}
	annotation.Notes = "New note"
	if _, err := r.Library.SaveAnnotation(t.Context(), annotation); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Library.Relationships(t.Context(), "CardA", -1); err != nil {
		t.Fatal(err)
	}
	initial.Cards[0].PlayedAt = nil
	if err := p.SaveLibrary(t.Context(), initial); err != nil {
		t.Fatal(err)
	}
	loaded, err := p.LoadLibrary(t.Context())
	if err != nil || loaded.Cards[0].PlayedAt != nil {
		t.Fatal("upstream cleared usage was retained", err)
	}
}

func assertLibraryUsageSeparation(t *testing.T, r *Runtime, card yoto.LibraryCard) {
	t.Helper()
	metadata, err := r.Library.LoadLibrary(t.Context())
	if err != nil || len(metadata.Cards) != 2 || metadata.Cards[0].PlayedAt != nil {
		t.Fatal("shared metadata contains usage", err)
	}
	p := r.PlayerLibrary()
	detail := yoto.CardDetail{Card: card, ContentsAvailable: true, Chapters: []yoto.CardChapter{{Key: "chapter", Title: "Chapter"}}}
	if err := p.SaveCardDetail(t.Context(), card.ID, 1, detail); err != nil {
		t.Fatal(err)
	}
	body, err := librarydb.New(r.Library.tenant.read).CachedCardDetail(t.Context(), librarydb.CachedCardDetailParams{CardID: card.ID, Version: 1})
	if err != nil || strings.Contains(body, "played_at") {
		t.Fatal("cached shared JSON persisted usage", err)
	}
	shared, found, err := r.Library.CachedCardDetail(t.Context(), card.ID, 1)
	if err != nil || !found || shared.Card.PlayedAt != nil {
		t.Fatal("shared cached detail contains usage", err)
	}
	composed, found, err := p.CachedCardDetail(t.Context(), card.ID, 1)
	if err != nil || !found || composed.Card.PlayedAt == nil || *composed.Card.PlayedAt != *card.PlayedAt {
		t.Fatal("Players detail lost usage", err)
	}
}

func TestRuntimeLibraryRejectsInvalidSyncAndReportsPartialCommit(t *testing.T) {
	t.Parallel()
	_, r := activatedRuntimeFixture(t)
	p := r.PlayerLibrary()
	before, err := p.LoadLibrary(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	invalid := library.Snapshot{SyncedAt: before.SyncedAt + 1, Cards: []yoto.LibraryCard{{ID: "A", Title: "Bad usage", Kind: "myo", PlayedAt: batteryValue(int64(-1))}}}
	if err := p.SaveLibrary(t.Context(), invalid); err == nil {
		t.Fatal("invalid sync accepted")
	}
	after, err := p.LoadLibrary(t.Context())
	if err != nil || after.SyncedAt != before.SyncedAt || len(after.Cards) != len(before.Cards) {
		t.Fatal("invalid sync changed stores", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := p.SaveLibrary(ctx, before); err == nil {
		t.Fatal("canceled sync accepted")
	}
	if _, err := r.Players.tenant.write.ExecContext(t.Context(), testSQL(t, "query-only.sql")); err != nil {
		t.Fatal(err)
	}
	for i := range before.Cards {
		before.Cards[i].CoverURL = ""
	}
	before.SyncedAt++
	before.Cards[0].Title = "Metadata committed before usage failure"
	if err := p.SaveLibrary(t.Context(), before); err == nil {
		t.Fatal("partial independent commit reported success")
	}
	if _, err := r.Players.tenant.write.ExecContext(t.Context(), testSQL(t, "query-write.sql")); err != nil {
		t.Fatal(err)
	}
	if err := p.SaveLibrary(t.Context(), before); err != nil {
		t.Fatal("retry did not recover partial sync", err)
	}
	after, err = p.LoadLibrary(t.Context())
	if err != nil || after.SyncedAt != before.SyncedAt || after.Cards[0].Title != before.Cards[0].Title {
		t.Fatal("retry lost metadata", err)
	}
}
