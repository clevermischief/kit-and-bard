package history

import (
	"log/slog"
	"testing"
	"time"

	"kitandbard/internal/actor"
)

func place(at, part, position int64) PlaceAt {
	into := position % 600_000
	return PlaceAt{At: at, Part: part, PartTitle: "Chapter", PartPosition: &into, PartLength: 600_000, Position: &position, Length: 36_000_000}
}

func TestABookPlaceKeepsTheFirstReadingAndTheLatest(t *testing.T) {
	repo := &memoryRepository{entries: make(map[string]Entry)}
	s, err := New(t.Context(), repo, "one", slog.New(slog.DiscardHandler), Options{Now: func() time.Time { return time.UnixMilli(2_000_000) }})
	if err != nil {
		t.Fatal(err)
	}
	s.NotePlace("p", "card", "chapter", "track", place(1_000_000, 1, 0)) // nothing playing yet
	s.Update("ready", []actor.Snapshot{report(1_000_000)})
	s.NotePlace("p", "card", "chapter", "track", place(1_005_000, 3, 1_250_000))
	s.NotePlace("p", "other", "chapter", "track", place(1_006_000, 9, 9_000_000))
	s.NotePlace("p", "card", "chapter", "other", place(1_006_000, 9, 9_000_000))
	s.NotePlace("p", "card", "chapter", "track", place(1_900_000, 5, 2_400_000))
	s.NotePlace("p", "card", "chapter", "track", place(1_800_000, 4, 2_000_000)) // older than the one kept
	s.Update("ready", []actor.Snapshot{report(1_120_000)})
	if err := s.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(repo.entries) != 1 {
		t.Fatal(repo.entries)
	}
	for _, entry := range repo.entries {
		book := entry.Book
		if book == nil || book.Start.Part != 3 || *book.Start.Position != 1_250_000 || book.End.Part != 5 || *book.End.Position != 2_400_000 {
			t.Fatalf("%+v", book)
		}
		if entry.EndedAt != 1_120_000 {
			t.Fatal("a service's reading is not the player's evidence of play", entry.EndedAt)
		}
	}
}

func TestANewPlayStartsWithoutABookPlace(t *testing.T) {
	repo := &memoryRepository{entries: make(map[string]Entry)}
	s, err := New(t.Context(), repo, "one", slog.New(slog.DiscardHandler), Options{Now: func() time.Time { return time.UnixMilli(2_000_000) }})
	if err != nil {
		t.Fatal(err)
	}
	s.Update("ready", []actor.Snapshot{report(1_000_000)})
	s.NotePlace("p", "card", "chapter", "track", place(1_005_000, 3, 1_250_000))
	next := report(1_010_000)
	next.ChapterKey = "02"
	s.Update("ready", []actor.Snapshot{next})
	s.NotePlace("p", "card", "chapter", "track", place(1_011_000, 4, 1_300_000)) // the earlier track
	if err := s.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(repo.entries) != 2 {
		t.Fatal(repo.entries)
	}
	for _, entry := range repo.entries {
		if (entry.ChapterKey == "02") != (entry.Book == nil) {
			t.Fatalf("%s %+v", entry.ChapterKey, entry.Book)
		}
		if entry.Book != nil && entry.Book.End.Part != 3 {
			t.Fatalf("a reading for another track reached this play: %+v", entry.Book)
		}
	}
}

func TestJoinedFragmentsKeepTheFirstStartAndTheLastEnd(t *testing.T) {
	first := &BookPlace{Start: place(1, 2, 100), End: place(2, 2, 200)}
	last := &BookPlace{Start: place(3, 3, 300), End: place(4, 4, 400)}
	joined := joinBook(first, last)
	if joined.Start.At != 1 || joined.End.At != 4 || joinBook(nil, last) != last || joinBook(first, nil) != first || joinBook(nil, nil) != nil {
		t.Fatalf("%+v", joined)
	}
}
