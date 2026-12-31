package library

import (
	"context"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"kitandbard/internal/yoto"
)

type warmArtworkFake struct {
	mu      sync.Mutex
	sources map[string]bool
	covers  map[string]bool
}

func (f *warmArtworkFake) URL(source, _ string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if source == "" {
		return ""
	}
	f.sources[source] = true
	return "/api/v1/artwork/" + strings.Repeat("a", 64)
}
func (f *warmArtworkFake) CoverURL(source, _ string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if source == "" {
		return ""
	}
	f.covers[source] = true
	return "/api/v1/artwork/" + strings.Repeat("b", 64) + "/tile1"
}

// saw reports, under the lock the warmer writes with, whether source was registered as an
// image or as a cover.
func (f *warmArtworkFake) saw(source string) (image, cover bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sources[source], f.covers[source]
}
func (*warmArtworkFake) Warm(ctx context.Context, _ string) error { return ctx.Err() }
func (*warmArtworkFake) Prune(ctx context.Context) error          { return ctx.Err() }

func TestWarmIndexesOffscreenIconsAndReusesVersionedDetailStorage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		version := int64(1)
		card := yoto.LibraryCard{ID: "CardA", Title: "Story", Kind: "myo", CoverURL: "https://cdn.yoto.io/cover", ChangedAt: &version}
		repo := &memoryLibrary{snapshot: Snapshot{SyncedAt: time.Now().UnixMilli(), Cards: []yoto.LibraryCard{card}}}
		images := &warmArtworkFake{sources: make(map[string]bool), covers: make(map[string]bool)}
		var saved yoto.CardDetail
		found, fetches := false, 0
		s, err := New(Options{Repository: repo, Fetch: func(context.Context) ([]yoto.LibraryCard, error) { return nil, nil }, AccountVersion: func() uint64 { return 0 }, Now: time.Now, Ready: func(context.Context) bool { return true }, Artwork: images,
			LoadDetail: func(context.Context, string, int64) (yoto.CardDetail, bool, error) { return saved, found, nil },
			SaveDetail: func(_ context.Context, _ string, _ int64, detail yoto.CardDetail) error {
				saved, found = detail, true
				return nil
			},
			FetchDetail: func(context.Context, string) (yoto.CardDetail, error) {
				fetches++
				return yoto.CardDetail{Card: card, Chapters: []yoto.CardChapter{{Key: "chapter", Tracks: []yoto.CardTrack{{Key: "track", IconURL: "https://media-secure-v2.api.yotoplay.com/icons/abcdefgh"}}}}}, nil
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { defer close(done); s.Run(ctx) }()
		synctest.Wait()
		if icon, _ := images.saw("https://media-secure-v2.api.yotoplay.com/icons/abcdefgh"); !icon || fetches != 1 || s.WarmStatus().CardsDone != 1 {
			t.Fatal("offscreen metadata/icons were not warmed")
		}
		if image, cover := images.saw(card.CoverURL); !cover || image {
			t.Fatal("the cover was not warmed as a tile")
		}
		if len(s.details) != 0 {
			t.Fatal("background indexing occupied interactive selection cache")
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if fetches != 1 {
			t.Fatal("unchanged card metadata refetched")
		}
		cancel()
		<-done
		if _, err := s.Detail(t.Context(), "CardA"); err != nil || fetches != 1 {
			t.Fatal("Inspector did not reuse persisted details", err)
		}
	})
}
