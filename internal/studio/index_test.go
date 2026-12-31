package studio

import (
	"context"
	"testing"
	"time"

	"kitandbard/internal/streams"
	"kitandbard/internal/yoto"
)

func TestIndexReadsOwnCardsIntoTheLibrary(t *testing.T) {
	changed := time.UnixMilli(1800000000000)
	y := &fakeYoto{
		own: []yoto.OwnCard{{ID: "cardA", Title: "Bedtime", CoverURL: "https://c.example/a.png", UpdatedAt: changed}, {ID: "cardB", Title: "Gone"}},
		bodies: map[string]yoto.OwnCardBody{"cardA": {ID: "cardA", Title: "Bedtime", Source: []byte(`{}`), Tracks: []yoto.OwnTrack{
			{Title: "One", Type: "audio", Format: "opus", Channels: "stereo", TrackURL: "yoto:#abc", Duration: 61.5, FileSize: 1000, Label: "A", Icon: "yoto:#i1"},
			{Title: "", Chapter: 1, Type: "audio", Format: "aac", Channels: "1", TrackURL: "yoto:#def", Duration: 10},
			{Title: "Radio", Chapter: 2, Type: "stream", Format: "mp3", TrackURL: "https://radio.example/live"},
			{Title: "No format", Chapter: 3, Type: "audio", TrackURL: "yoto:#ghi", Duration: 5},
		}}},
	}
	s, store := newTestService(t, y)
	store.indexed["cardOld"] = changed // deleted in the Yoto app since the last read
	s.index(t.Context())
	card, ok := store.library["cardA"]
	if !ok || len(store.audio) != 0 || card.CoverURL == "" || !card.Editable || len(card.Tracks) != 4 {
		t.Fatalf("library %+v audio %+v", store.library, store.audio)
	}
	assertIndexedTracks(t, card.Tracks)
	if _, kept := store.indexed["cardOld"]; kept {
		t.Fatal("a card deleted in the Yoto app is still listed")
	}
	if state := s.IndexState(); state.Running || state.Finished.IsZero() {
		t.Fatal("unreadable card B must not hide card A, but the read is reported unfinished", state)
	}
	reads := y.reads
	s.index(t.Context())
	if y.reads != reads+1 { // card A unchanged and skipped; card B (no date, unreadable) tried again
		t.Fatalf("reads %d then %d", reads, y.reads)
	}
}

func assertIndexedTracks(t *testing.T, tr []LibraryTrack) {
	t.Helper()
	if tr[0].Audio.SHA256 != "abc" || tr[0].Label != "A" || tr[0].Icon != "yoto:#i1" || tr[1].Audio.Channels != "" {
		t.Fatalf("audio tracks %+v", tr)
	}
	if tr[2].StreamURL == "" || tr[2].Audio != nil || tr[3].Audio != nil || tr[3].StreamURL != "" {
		t.Fatalf("stream and unusable tracks %+v", tr)
	}
}

func TestIndexMarksPodcastCardsReadOnly(t *testing.T) {
	y := &fakeYoto{own: []yoto.OwnCard{{ID: "pod", Title: "Pod"}},
		bodies: map[string]yoto.OwnCardBody{"pod": {ID: "pod", Title: "Pod", Podcast: true, Source: []byte(`{}`)}}}
	s, store := newTestService(t, y)
	s.index(t.Context())
	if store.library["pod"].Editable {
		t.Fatal("a podcast card must not be editable")
	}
}

func TestRefreshIndexIsBoundedByAgeAndRetryDelay(t *testing.T) {
	s, _ := newTestService(t, &fakeYoto{})
	s.RefreshIndex(false)
	s.RefreshIndex(true) // already queued
	if len(s.indexJobs) != 1 || !s.IndexState().Running {
		t.Fatal("first refresh not queued")
	}
	<-s.indexJobs
	s.index(context.Background())
	s.RefreshIndex(true) // within a minute of the last try
	if len(s.indexJobs) != 0 {
		t.Fatal("refresh repeated too soon")
	}
}

type fakeChecker struct{ result streams.Result }

func (f fakeChecker) Check(context.Context, string, bool) streams.Checked {
	return streams.Checked{Result: f.result, CheckedAt: time.UnixMilli(1)}
}

func TestCheckStreamHidesTargetUnlessPlayable(t *testing.T) {
	s, _ := newTestService(t, &fakeYoto{})
	if _, err := s.CheckStream(t.Context(), "https://radio.example/a", false); err != ErrNoStreamCheck {
		t.Fatal("check without a checker", err)
	}
	s.opts.Streams = fakeChecker{streams.Result{Status: "up", Format: "mp3", Playlist: true, Target: "https://cdn.example/live"}}
	got, err := s.CheckStream(t.Context(), "http://radio.example/a.m3u", false)
	if err != nil || got.ListenURL != "https://cdn.example/live" || !got.Inline || got.Target != "" {
		t.Fatal(got, err)
	}
	s.opts.Streams = fakeChecker{streams.Result{Status: "unsupported", Reason: "playlist", Playlist: true, Target: "http://x.example/b.pls"}}
	if got, _ := s.CheckStream(t.Context(), "http://192.168.1.2/a.m3u", false); got.ListenURL != "" || !got.HomeNetwork {
		t.Fatal(got)
	}
	if _, err := s.CheckStream(t.Context(), "ftp://radio.example/a", false); err != ErrInvalid {
		t.Fatal("bad address accepted", err)
	}
}

type fakePlayable struct{ reads int }

func (f *fakePlayable) PlayableTracks(context.Context, string) (map[[2]string]string, error) {
	f.reads++
	return map[[2]string]string{{"01", "01"}: "https://media.example/one?sig=x"}, nil
}

func TestListenURLOnlyForOwnCardsAndReadOncePerHour(t *testing.T) {
	s, store := newTestService(t, &fakeYoto{})
	if _, err := s.ListenURL(t.Context(), "cardA", "01", "01"); err != ErrNoListen {
		t.Fatal("listen without a source", err)
	}
	play := &fakePlayable{}
	s.opts.Playable = play
	if _, err := s.ListenURL(t.Context(), "shared", "01", "01"); err != ErrNotFound || play.reads != 0 {
		t.Fatal("a card not in the household's library must not be read", err)
	}
	store.indexed["cardA"] = time.UnixMilli(1)
	for range 2 {
		if url, err := s.ListenURL(t.Context(), "cardA", "01", "01"); err != nil || url == "" {
			t.Fatal(url, err)
		}
	}
	if _, err := s.ListenURL(t.Context(), "cardA", "09", "01"); err != ErrNotFound || play.reads != 1 {
		t.Fatal("reads", play.reads, err)
	}
}
