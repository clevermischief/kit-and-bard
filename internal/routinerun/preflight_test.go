package routinerun

import (
	"context"
	"errors"
	"testing"
	"time"

	"kitandbard/internal/routines"
	"kitandbard/internal/yoto"
)

func streamCard() yoto.CardDetail {
	return yoto.CardDetail{Card: yoto.LibraryCard{ID: "s1", Title: "Night Radio"}, Revision: "rev1", Chapters: []yoto.CardChapter{
		{Key: "01", Tracks: []yoto.CardTrack{{Key: "01", Type: "audio"}}},
		{Key: "02", Tracks: []yoto.CardTrack{{Key: "01", Type: "stream"}, {Key: "02", Type: "audio"}}}}}
}

func TestStreamTrackIsTheTrackPlayedFirst(t *testing.T) {
	card := streamCard()
	for _, c := range []struct {
		chapter, track       string
		wantChapter, wantKey string
		stream               bool
	}{
		{"", "", "01", "01", false},
		{"02", "", "02", "01", true},
		{"02", "01", "02", "01", true},
		{"02", "02", "02", "02", false},
		{"09", "", "", "", false},
	} {
		chapter, track, stream := streamTrack(card, c.chapter, c.track)
		if chapter != c.wantChapter || track != c.wantKey || stream != c.stream {
			t.Fatalf("%s/%s: got %s/%s %v", c.chapter, c.track, chapter, track, stream)
		}
	}
}

// streamHarness plays card s1's stream chapter and records what the check saw.
func streamHarness(t *testing.T, up bool, err error) (*harness, chan string, chan [3]string) {
	h := newHarness(t, routine(1, routines.Step{Type: routines.StepPlay, CardID: "s1", ChapterKey: "02", Scope: routines.ScopeCard}))
	h.r.opts.Library = fakeLibrary{"s1": streamCard()}
	down, checked := make(chan string, 2), make(chan [3]string, 2)
	h.r.opts.Streams = &StreamCheck{
		Check: func(_ context.Context, card, chapter, track string) (bool, error) {
			checked <- [3]string{card, chapter, track}
			return up, err
		},
		Down: func(routine, card string) { down <- routine + "|" + card },
	}
	h.player("p1", nil)
	return h, down, checked
}

func TestARoutineStreamThatDoesNotAnswerAlertsButStillPlays(t *testing.T) {
	h, down, checked := streamHarness(t, false, nil)
	if err := h.r.start(t.Context()); err != nil {
		t.Fatal(err)
	}
	start := h.command()
	if start.Start == nil || start.Start.CardID != "s1" || start.Start.ChapterKey != "02" {
		t.Fatalf("play %+v", start)
	}
	select {
	case got := <-checked:
		if got != [3]string{"s1", "02", "01"} {
			t.Fatalf("checked %v", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("stream not checked")
	}
	select {
	case got := <-down:
		if got != "R|Night Radio" {
			t.Fatalf("alert %q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no alert")
	}
}

func TestAnsweringOrUncheckableStreamsStayQuiet(t *testing.T) {
	for name, c := range map[string]struct {
		up  bool
		err error
	}{"up": {true, nil}, "unreadable": {false, errors.New("no stream")}} {
		t.Run(name, func(t *testing.T) {
			h, down, checked := streamHarness(t, c.up, c.err)
			if err := h.r.start(t.Context()); err != nil {
				t.Fatal(err)
			}
			h.command()
			<-checked
			h.r.work.Wait()
			if len(down) != 0 {
				t.Fatal("alerted", <-down)
			}
		})
	}
}

func TestAudioCardsAreNotChecked(t *testing.T) {
	h := newHarness(t, routine(1, routines.Step{Type: routines.StepPlay, CardID: "c1", Scope: routines.ScopeCard}))
	h.r.opts.Streams = &StreamCheck{
		Check: func(context.Context, string, string, string) (bool, error) {
			t.Fatal("audio checked")
			return false, nil
		},
		Down: func(string, string) { t.Fatal("alerted") },
	}
	h.player("p1", nil)
	if err := h.r.start(t.Context()); err != nil {
		t.Fatal(err)
	}
	h.command()
	h.r.work.Wait()
}
