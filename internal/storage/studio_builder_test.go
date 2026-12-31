package storage

import (
	"errors"
	"slices"
	"testing"
	"time"

	"kitandbard/internal/builder"
	"kitandbard/internal/modules"
	"kitandbard/internal/studio"
)

func TestStudioDraftsRoundTripWithRevisions(t *testing.T) {
	t.Parallel()
	s := openStudioRuntime(t, t.TempDir(), modules.Studio).Studio
	ctx, now := t.Context(), time.UnixMilli(1800000000000)
	loud := true
	body := studio.Body{Draft: builder.Draft{Title: "Book", Items: []builder.Item{
		{Title: "One", Loudnorm: &loud, Audio: &builder.AudioRef{SHA256: "abc", Format: "opus", Channels: "mono", Duration: 61.5, FileSize: 9}},
		{Title: "Two", Upload: "up_2"},
	}}}
	d, err := s.CreateDraft(ctx, now, body)
	if err != nil || d.Revision != 1 {
		t.Fatal(d, err)
	}
	got, err := s.Draft(ctx, d.ID)
	if err != nil || got.Body.Items[0].Audio.Duration != 61.5 || !*got.Body.Items[0].Loudnorm || got.Body.Items[1].Upload != "up_2" || !got.UpdatedAt.Equal(now) {
		t.Fatal(got, err)
	}
	checkStudioDraftRevisions(t, s, got)
}

func checkStudioDraftRevisions(t *testing.T, s *Store, got studio.Draft) {
	t.Helper()
	ctx, now := t.Context(), time.UnixMilli(1800000000000)
	d := got
	got.Body.Cards = []string{"cardA", "cardB"}
	saved, err := s.UpdateDraft(ctx, now.Add(time.Minute), got)
	if err != nil || saved.Revision != 2 {
		t.Fatal(saved, err)
	}
	if _, err := s.UpdateDraft(ctx, now, got); !errors.Is(err, studio.ErrConflict) {
		t.Fatal("stale revision saved", err)
	}
	list, err := s.Drafts(ctx, 10)
	if err != nil || len(list) != 1 || !slices.Equal(list[0].Body.Cards, []string{"cardA", "cardB"}) || list[0].Body.Title != "Book" {
		t.Fatal(list, err)
	}
	if err := s.DeleteDraft(ctx, d.ID, 1); !errors.Is(err, studio.ErrConflict) {
		t.Fatal("stale delete", err)
	}
	if err := s.DeleteDraft(ctx, d.ID, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Draft(ctx, d.ID); !errors.Is(err, studio.ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := s.UpdateDraft(ctx, now, saved); !errors.Is(err, studio.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestStudioAudioAndCards(t *testing.T) {
	t.Parallel()
	s := openStudioRuntime(t, t.TempDir(), modules.Studio).Studio
	ctx, now := t.Context(), time.UnixMilli(1800000000000)
	a := studio.Audio{AudioRef: builder.AudioRef{SHA256: "abc", Format: "opus", Channels: "stereo", Duration: 3, FileSize: 4, Loudnorm: true},
		Title: "One", Source: "upload", AddedAt: now}
	if err := s.SaveAudio(ctx, a); err != nil {
		t.Fatal(err)
	}
	a.Format = "aac" // the same hash again updates the transcode details
	if err := s.SaveAudio(ctx, a); err != nil {
		t.Fatal(err)
	}
	all, err := s.Audio(ctx, 10)
	if err != nil || len(all) != 1 || all[0].AudioRef != a.AudioRef || all[0].Title != "One" || !all[0].AddedAt.Equal(now) {
		t.Fatal(all, err)
	}
	if err := s.SaveCard(ctx, now, "cardA", "Book", []byte(`{"cardId":"cardA"}`)); err != nil {
		t.Fatal(err)
	}
	checkStudioLibrary(t, s, now)
}

func checkStudioLibraryRead(t *testing.T, s *Store, card studio.IndexedCard) {
	t.Helper()
	cards, err := s.LibraryCards(t.Context())
	if err != nil || len(cards) != 2 || cards[0].ID != "cardA" || !cards[0].MadeHere || cards[1].CoverURL != card.CoverURL || !cards[1].Editable {
		t.Fatal(cards, err)
	}
	got := cards[1].Tracks
	if len(got) != 3 || *got[0].Audio != *card.Tracks[0].Audio || got[0].Label != "A" {
		t.Fatalf("audio track %+v", got)
	}
	if got[1].StreamURL == "" || got[1].Audio != nil || got[2].Audio != nil || got[2].StreamURL != "" {
		t.Fatalf("stream and unusable tracks %+v", got)
	}
}

func checkStudioLibrary(t *testing.T, s *Store, now time.Time) {
	t.Helper()
	ctx, changed := t.Context(), now.Add(-time.Hour)
	tracks := []studio.LibraryTrack{
		{Chapter: 0, ChapterKey: "01", ChapterTitle: "First", Label: "A", TrackKey: "01", Title: "One", Icon: "yoto:#icon1", IconURL: "https://i.example/1",
			Audio: &builder.AudioRef{SHA256: "abc", Format: "opus", Channels: "stereo", Duration: 61.5, FileSize: 9}},
		{Chapter: 1, ChapterKey: "02", Title: "Radio", StreamURL: "https://radio.example/live"},
		{Chapter: 1, ChapterKey: "02", TrackKey: "02", Title: "No format"},
	}
	card := studio.IndexedCard{ID: "cardB", Title: "Older", CoverURL: "https://c.example/cover.png", UpdatedAt: changed, Editable: true, Tracks: tracks, Body: []byte(`{}`)}
	if err := s.SaveIndexedCard(ctx, now, card); err != nil {
		t.Fatal(err)
	}
	versions, err := s.CardVersions(ctx)
	if err != nil || len(versions) != 2 || !versions["cardB"].Equal(changed) || !versions["cardA"].Equal(now) {
		t.Fatal(versions, err)
	}
	checkStudioLibraryRead(t, s, card)
	card.Tracks = tracks[:1] // read again after an edit in the Yoto app: tracks replaced
	if err := s.SaveIndexedCard(ctx, now, card); err != nil {
		t.Fatal(err)
	}
	if err := s.ForgetCard(ctx, "cardA"); err != nil {
		t.Fatal(err)
	}
	if cards, err := s.LibraryCards(ctx); err != nil || len(cards) != 2 || len(cards[0].Tracks) != 1 || !cards[1].Archived {
		t.Fatal(cards, err)
	}
}

func TestStudioEditDraftsAndCardVersions(t *testing.T) {
	t.Parallel()
	s := openStudioRuntime(t, t.TempDir(), modules.Studio).Studio
	ctx, now := t.Context(), time.UnixMilli(1800000000000)
	if _, ok, err := s.DraftForCard(ctx, "cardA"); ok || err != nil {
		t.Fatal("no draft yet", ok, err)
	}
	d, err := s.CreateDraft(ctx, now, studio.Body{Draft: builder.Draft{Title: "Bedtime"}, Edit: &studio.Edit{CardID: "cardA", UpdatedAt: 5}})
	if err != nil {
		t.Fatal(err)
	}
	if got, ok, err := s.DraftForCard(ctx, "cardA"); !ok || err != nil || got.ID != d.ID || got.Body.Edit.UpdatedAt != 5 {
		t.Fatal(got, ok, err)
	}
}
