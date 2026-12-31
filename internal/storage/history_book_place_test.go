package storage

import (
	"testing"

	"kitandbard/internal/history"
	"kitandbard/internal/players"
)

func TestABookPlaceIsKeptWithItsPlayAndAnEmptyOneLeavesItAlone(t *testing.T) {
	t.Parallel()
	s := openTestStore(t, t.TempDir())
	ctx := t.Context()
	if err := s.SavePlayerSnapshots(ctx, []players.Record{savedPlayer("p")}); err != nil {
		t.Fatal(err)
	}
	start, end, into := int64(1_250_000), int64(2_400_000), int64(50_000)
	book := &history.BookPlace{
		Start: history.PlaceAt{At: 1100, Part: 3, PartTitle: "Chapter 2", PartPosition: &into, PartLength: 600_000, Position: &start, Length: 36_000_000},
		End:   history.PlaceAt{At: 1400, Part: 5, PartTitle: "Chapter 4", Position: &end},
	}
	entry := history.Entry{ID: "e1", PlayerID: "p", CardID: "c", StartedAt: 1000, EndedAt: 1500, Book: book}
	if err := s.SaveHistory(ctx, []history.Entry{entry}, 0); err != nil {
		t.Fatal(err)
	}
	entry.Book, entry.EndedAt = nil, 1600 // a later save of the play without a reading
	if err := s.SaveHistory(ctx, []history.Entry{entry}, 0); err != nil {
		t.Fatal(err)
	}
	rows, err := reportReader(s).HistoryReport(ctx, history.Filter{From: 0, To: 5000})
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	got := rows[0].Book
	if got == nil || got.Start.Part != 3 || got.Start.PartTitle != "Chapter 2" || *got.Start.PartPosition != into || *got.Start.Position != start ||
		got.Start.Length != 36_000_000 || got.End.Part != 5 || *got.End.Position != end || got.End.PartPosition != nil {
		t.Fatalf("%+v", got)
	}
}
