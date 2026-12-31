package library

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

func TestActorSelectionCacheValidatesSeekTargetsAndBounds(t *testing.T) {
	var version atomic.Uint64
	at := time.Unix(1800000000, 0)
	length := int64(300)
	repo := &memoryLibrary{snapshot: Snapshot{SyncedAt: 1, Cards: []yoto.LibraryCard{{ID: "A", Title: "Story", Kind: "official"}}}}
	s, err := New(Options{Repository: repo, AccountVersion: version.Load, Now: func() time.Time { return at }, Fetch: func(context.Context) ([]yoto.LibraryCard, error) { return nil, nil },
		FetchDetail: func(context.Context, string) (yoto.CardDetail, error) {
			return yoto.CardDetail{Card: repo.snapshot.Cards[0], ContentsAvailable: true, Chapters: []yoto.CardChapter{{Key: "chapter", Tracks: []yoto.CardTrack{{Key: "file", Duration: &length}, {Key: "stream", Type: "stream", Duration: &length}, {Key: "unknown"}}}}}, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	detail, err := s.Detail(t.Context(), "A")
	if err != nil {
		t.Fatal(err)
	}
	seconds := 123
	selection := yoto.CardSelection{CardID: "A", Revision: detail.Revision, ChapterKey: "chapter", TrackKey: "file", SecondsIn: &seconds}
	if !s.AllowStart(selection) {
		t.Fatal("valid file seek rejected")
	}
	for _, key := range []string{"stream", "unknown", "missing"} {
		selection.TrackKey = key
		if s.AllowStart(selection) {
			t.Fatal("invalid track seek accepted", key)
		}
	}
	selection.TrackKey = "file"
	seconds = 300
	if s.AllowStart(selection) {
		t.Fatal("end/out of bounds accepted")
	}
	seconds = 0
	if !s.AllowStart(selection) {
		t.Fatal("explicit restart zero rejected")
	}
	selection.Revision = strings.Repeat("c", 64)
	if s.AllowStart(selection) {
		t.Fatal("stale detail accepted")
	}
	selection.Revision = detail.Revision
	version.Add(1)
	if s.AllowStart(selection) {
		t.Fatal("old account seek accepted")
	}
}
