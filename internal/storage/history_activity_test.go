package storage

import (
	"testing"

	"kitandbard/internal/actor"
	"kitandbard/internal/history"
	"kitandbard/internal/players"
)

func TestHistorySourceAndPlaySendFollowReportVisibility(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	s := openTestStore(t, t.TempDir())
	prepareActivityPlayers(t, s)
	sends := []history.PlaySend{
		{ID: "action", PlayerID: "visible", CardID: "CardA", SentAt: 1000},
		{ID: "unmatched", PlayerID: "visible", CardID: "CardB", SentAt: 3000},
		{ID: "private", PlayerID: "hidden", CardID: "CardA", SentAt: 1000},
	}
	entries := []history.Entry{{ID: "play", PlayerID: "visible", CardID: "CardA", StartedAt: 2000, EndedAt: 2500,
		Source: "kit_and_bard", SourceStartedAt: 2000, PlaySendID: "action"},
		{ID: "remote", PlayerID: "visible", CardID: "CardB", StartedAt: 1100, EndedAt: 1200, Source: actor.RemoteStart}}
	if err := s.SaveHistoryActivity(ctx, entries, sends, 0); err != nil {
		t.Fatal(err)
	}
	report := s.PlayerReports(s.LibraryReportMetadata())
	f := history.Filter{From: 0, To: 5000}
	plays, err := report.HistoryReport(ctx, f)
	if err != nil || len(plays) != 2 || plays[0].Source != "kit_and_bard" || plays[0].SourceStartedAt != 2000 || plays[1].Source != actor.RemoteStart {
		t.Fatalf("source did not round trip: %#v %v", plays, err)
	}
	journal, err := report.HistoryPlaySends(ctx, f)
	if err != nil || len(journal) != 2 || journal[0].Matched || !journal[1].Matched {
		t.Fatalf("incorrect journal or hidden-player filtering: %#v %v", journal, err)
	}
	if err := s.SaveHistoryActivity(ctx, nil, nil, 2600); err != nil {
		t.Fatal(err)
	}
	journal, err = report.HistoryPlaySends(ctx, f)
	if err != nil || len(journal) != 1 || journal[0].SentAt != 3000 {
		t.Fatalf("play-send retention did not prune: %#v %v", journal, err)
	}
}

func prepareActivityPlayers(t *testing.T, s *Store) {
	t.Helper()
	ctx := t.Context()
	roster := []players.Record{{ID: "visible", Active: true, Name: "Visible"}, {ID: "hidden", Active: true, Name: "Hidden"}}
	if err := s.SavePlayerSnapshots(ctx, roster); err != nil {
		t.Fatal(err)
	}
	current, err := s.LoadPlayers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutPlayerPreferences(ctx, players.Change{Revision: current.Revision, Players: []players.Preference{
		{ID: "visible"}, {ID: "hidden", Hidden: true},
	}}); err != nil {
		t.Fatal(err)
	}
}
