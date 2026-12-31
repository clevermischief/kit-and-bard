package main

import (
	"context"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/routines"
	"kitandbard/internal/services"
	"kitandbard/internal/sessionwatch"
	"kitandbard/internal/streamwatch"
	"kitandbard/internal/yoto"
)

const bookURL = "https://audio.example/s/book"

type oneBook struct{ session services.Session }

func (oneBook) Connections(context.Context) ([]services.Connection, error) {
	return []services.Connection{{ID: 1, HasKey: true}}, nil
}
func (oneBook) Addresses(context.Context, int64) ([]services.Address, error) {
	return []services.Address{{ID: "a1", Item: "book", URL: bookURL}}, nil
}
func (b oneBook) Sessions(context.Context, int64) ([]services.Session, error) {
	return []services.Session{b.session}, nil
}
func (oneBook) Command(context.Context, int64, string, services.Command) (services.Speeds, error) {
	return services.Speeds{}, nil
}
func (oneBook) Sources(context.Context, string) (yoto.CardSources, error) {
	return yoto.CardSources{{"01", "01"}: {URL: bookURL, Stream: true}}, nil
}
func (oneBook) Detail(context.Context, string) (yoto.CardDetail, error) {
	return yoto.CardDetail{}, nil
}
func (oneBook) ValidateSelection(context.Context, yoto.CardSelection) error { return nil }

// What a connected service says about a stream reaches the routines, and wakes them.
func TestRoutinesSeeTheChapterOfAStream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		book := oneBook{session: services.Session{ID: "s1", Item: "book", HeardOn: []string{"a1"}, Part: 7, Rate: 1.25, Read: time.Now(),
			PartClock: &services.Clock{Position: 90500 * time.Millisecond, Length: 10 * time.Minute}}}
		playing, pokes := &streamPlaying{}, 0
		poke := func() { pokes++ }
		playing.poke.Store(&poke)
		watcher, err := sessionwatch.New(sessionwatch.Options{Services: book, Library: book, Now: time.Now, Logger: slog.New(slog.DiscardHandler),
			Changed: playing.changed, Commands: func(context.Context, string, actor.ControlRequest) error { return nil }})
		if err != nil {
			t.Fatal(err)
		}
		seen := []streamwatch.Observation{{PlayerID: "p1", CardID: "c1", ChapterKey: "01", TrackKey: "01", Online: true, Stream: true, Playing: true}}
		playing.Observe(ctx, seen)
		if stream, part := playing.on("p1", "c1", "01", "01"); !stream || part != (routines.StreamPart{}) || pokes != 1 {
			t.Fatal("a stream with no service", stream, part, pokes)
		}
		playing.Observe(ctx, seen)
		if pokes != 1 {
			t.Fatal("woken though nothing changed")
		}
		playing.sessions.Store(watcher)
		watcher.Observe(ctx, seen)
		go watcher.Run(ctx)
		synctest.Wait()
		want := routines.StreamPart{Number: 7, Position: 90, Length: 600, Rate: 1.25, At: book.session.Read}
		if stream, part := playing.on("p1", "c1", "01", "01"); !stream || part != want || pokes != 2 {
			t.Fatalf("%v %+v, %d pokes", stream, part, pokes)
		}
		if stream, part := playing.on("p1", "c1", "02", "01"); stream || part.Number != 0 {
			t.Fatal("another track has this one's chapter", part)
		}
		cancel()
		synctest.Wait()
	})
}

func TestAPausedOrUnnamedChapterStandsStill(t *testing.T) {
	if part := partOf(&sessionwatch.Playing{Part: 2, Rate: 1, Paused: true}); part.Number != 2 || part.Rate != 0 || part.Length != 0 {
		t.Fatalf("%+v", part)
	}
	if part := partOf(&sessionwatch.Playing{Rate: 1}); part != (routines.StreamPart{}) {
		t.Fatalf("%+v", part)
	}
}
