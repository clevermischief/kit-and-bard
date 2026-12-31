package storage

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/history"
	"kitandbard/internal/players"
	"kitandbard/internal/yoto"
)

func TestHistoryRecordsWithoutBrowserAndSurvivesDatabaseReopen(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	s, err := Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Unix(1800000000, 0)
	now := func() time.Time { return at.Add(2 * time.Minute) }
	collector, err := history.New(t.Context(), s, "before", slog.New(slog.DiscardHandler), history.Options{Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SavePlayerSnapshots(t.Context(), []players.Record{savedPlayer("a")}); err != nil {
		t.Fatal(err)
	}
	state := actor.New(actor.Identity{ID: "a"})
	packet, err := actor.Decode(yoto.TopicEvents, []byte(`{"cardId":"CardA","playbackStatus":"playing","chapterKey":"c","trackKey":"t","chapterTitle":"Observed chapter"}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, second := range []int{0, 30, 60} {
		received := at.Add(time.Duration(second) * time.Second)
		state = actor.Apply(state, packet, received)
		collector.Update("ready", []actor.Snapshot{actor.Project(state, received)})
	}
	if err := collector.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	s = openTestStore(t, root)
	restarted, err := history.New(t.Context(), s, "after", slog.New(slog.DiscardHandler), history.Options{Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if err := restarted.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	page, err := reportReader(s).History(t.Context(), history.Filter{From: at.UnixMilli(), To: now().UnixMilli() + 1})
	if err != nil || len(page.Entries) != 1 {
		t.Fatal("restart recorded more than the play", page, err)
	}
	assertReopenedHistory(t, page)
}

func assertReopenedHistory(t *testing.T, page history.Page) {
	t.Helper()
	play := page.Entries[0]
	if play.EndedAt-play.StartedAt != 60000 || play.ChapterTitle != "Observed chapter" {
		t.Fatal("restart extended listening", play)
	}
}

func TestHistoryConcurrentPublishingAndFlush(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	if err := s.SavePlayerSnapshots(t.Context(), []players.Record{savedPlayer("a")}); err != nil {
		t.Fatal(err)
	}
	at := time.Unix(1800000000, 0)
	collector, err := history.New(t.Context(), s, "concurrent", slog.New(slog.DiscardHandler), history.Options{Now: func() time.Time { return at }})
	if err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	workers.Go(func() {
		for i := range 100 {
			collector.Update("ready", []actor.Snapshot{{Player: actor.Identity{ID: "a"}, Connection: "online", Playback: "playing", CardID: "CardA", PlaybackObservedAt: at.UnixMilli() + int64(i)}})
		}
	})
	workers.Go(func() {
		for range 20 {
			if err := collector.Flush(context.Background()); err != nil {
				t.Error(err)
			}
		}
	})
	workers.Wait()
	if err := collector.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	heads, err := s.HistoryHeads(t.Context())
	if err != nil || len(heads) != 1 || heads[0].EndedAt != at.UnixMilli()+99 {
		t.Fatal("concurrent save lost the newest report", heads, err)
	}
}
