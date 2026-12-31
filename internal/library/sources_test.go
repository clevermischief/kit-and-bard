package library

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"kitandbard/internal/yoto"
)

func TestSourcesIndexStreamTracksOfCurrentCards(t *testing.T) {
	repo := &memoryLibrary{snapshot: Snapshot{Cards: []yoto.LibraryCard{{ID: "CardA", Title: "Radio"}}, SyncedAt: 1}}
	source := json.RawMessage(`{"card":{"content":{"chapters":[{"key":"c1","tracks":[{"key":"t1","type":"stream","trackUrl":"https://radio.example/a"}]}]}}}`)
	s, err := New(Options{Repository: repo, AccountVersion: func() uint64 { return 0 }, Now: func() time.Time { return time.Unix(1800000000, 0) },
		Fetch: func(context.Context) ([]yoto.LibraryCard, error) { return nil, nil },
		FetchDetail: func(_ context.Context, id string) (yoto.CardDetail, error) {
			return yoto.CardDetail{Card: yoto.LibraryCard{ID: id, Title: "Radio"}, Source: source,
				Chapters: []yoto.CardChapter{{Key: "c1", Tracks: []yoto.CardTrack{{Key: "t1", Type: "stream"}, {Key: "t2"}}}}}, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	if refs, err := s.StreamTracks(t.Context()); err != nil || len(refs) != 0 {
		t.Fatal("index should start empty")
	}
	sources, err := s.Sources(t.Context(), "CardA")
	if err != nil || sources[[2]string{"c1", "t1"}].URL != "https://radio.example/a" {
		t.Fatal("sources not read", err)
	}
	refs, err := s.StreamTracks(t.Context())
	if err != nil || len(refs) != 1 || refs[0] != (StreamRef{Card: "CardA", Chapter: "c1", Track: "t1"}) {
		t.Fatalf("stream index = %+v %v", refs, err)
	}
	repo.snapshot.Cards = nil
	if refs, _ := s.StreamTracks(t.Context()); len(refs) != 0 {
		t.Fatal("removed card still listed")
	}
	if _, err := s.Sources(t.Context(), "CardA"); err == nil {
		t.Fatal("removed card's sources returned")
	}
}
