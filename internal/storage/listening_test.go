package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/history"
	"kitandbard/internal/listeners"
	"kitandbard/internal/listening"
)

const listeningMinute = int64(60000)

type listeningHarness struct {
	store   *Store
	now     time.Time
	zone    *time.Location
	ready   []string
	hidden  string
	history int
	who     listening.Listeners
}

func (h *listeningHarness) service(t *testing.T) *listening.Service {
	t.Helper()
	metadata := h.store.LibraryReportMetadata()
	service, err := listening.New(t.Context(), listening.Options{Store: h.store, Chapters: metadata.ListeningChapters, Titles: h.store.PlayerReports(metadata).ListeningTitles,
		Hidden: func(id string) bool { return id == h.hidden }, Zone: func() *time.Location { return h.zone }, HistoryDays: func() int { return h.history }, Listeners: h.who,
		Ready: func(kind string) { h.ready = append(h.ready, kind) }, Now: func() time.Time { return h.now }, Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func newListeningHarness(t *testing.T) *listeningHarness {
	t.Helper()
	zone, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Fatal(err)
	}
	store := openTestStore(t, t.TempDir())
	for _, statement := range []string{
		`INSERT INTO players(device_id,tenant_id,name,product_type,sort_order,hidden,active,last_card_id,observed_at) VALUES
		 ('kitchen','default','Kitchen','v3',0,0,1,'',0),('bedroom','default','Bedroom','mini',1,0,1,'',0),('secret','default','Secret','mini',2,1,1,'',0)`,
		`INSERT INTO library_cards(card_id,tenant_id,title,cover_url,author,series,description,kind,current_member) VALUES ('Book','default','The Book','','','','','official',1),('Radio','default','Radio','','','','','official',1)`,
		`INSERT INTO card_details(card_id,version,body) VALUES
		 ('Book',1,'{"chapters":[{"key":"01","tracks":[{"key":"01","type":"audio","duration":600}]},{"key":"02","tracks":[{"key":"01","duration":10},{"key":"02","duration":10}]},{"key":"03","tracks":[{"key":"01","duration":600}]}]}'),
		 ('Radio',1,'{"chapters":[{"key":"01","tracks":[{"key":"01","type":"stream"}]}]}')`,
	} {
		if _, err := store.tenant.write.ExecContext(t.Context(), statement); err != nil {
			t.Fatal(err)
		}
	}
	return &listeningHarness{store: store, zone: zone, history: 365, now: time.Date(2026, 12, 6, 21, 0, 0, 0, zone)}
}

func (h *listeningHarness) play(t *testing.T, at time.Time, minutes int64, what ...string) {
	t.Helper()
	player, card, chapter := what[0], what[1], what[2]
	start := at.UnixMilli()
	err := h.store.SaveHistory(t.Context(), []history.Entry{{ID: fmt.Sprintf("%s-%d", player, start), PlayerID: player, CardID: card, ChapterKey: chapter,
		ChapterTitle: "Chapter " + chapter, StartedAt: start, EndedAt: start + minutes*listeningMinute}}, 0)
	if err != nil {
		t.Fatal(err)
	}
}

func (h *listeningHarness) at(day, hour, minute int) time.Time {
	return time.Date(2026, 12, day, hour, minute, 0, 0, h.zone)
}

func report(t *testing.T, s *listening.Service, q listening.Query) listening.ListeningReport {
	t.Helper()
	got, err := s.Report(t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestListeningTotalsFollowHistoryAndMatchActivity(t *testing.T) {
	t.Parallel()
	h := newListeningHarness(t)
	h.play(t, h.at(3, 19, 0), 10, "kitchen", "Book", "1")
	h.play(t, h.at(4, 23, 55), 10, "bedroom", "Book", "02") // over midnight
	h.play(t, h.at(5, 12, 0), 60, "secret", "Book", "03")
	h.play(t, h.at(6, 9, 0), 20, "kitchen", "Radio", "01")
	s := h.service(t)
	week := listening.Query{First: "2026-11-30", Last: "2026-12-06"}
	got := report(t, s, week)
	if got.Milliseconds != 40*listeningMinute || got.DaysListened != 4 || got.DaysInARow != 4 || !got.RowRunning || got.Cards != 2 || got.Sessions != 3 || got.Chapters != 3 {
		t.Fatalf("%+v", got)
	}
	if got.Finished != 2 || got.Played[1].Title != "The Book" && got.Played[0].Title != "The Book" {
		t.Fatalf("two players finish the book together without its end chapter: %+v", got.Played)
	}
	assertMatchesActivity(t, h, got)
	assertOnePlayer(t, s, week)
}

func assertOnePlayer(t *testing.T, s *listening.Service, week listening.Query) {
	t.Helper()
	// One player alone heard one chapter of three.
	if one := report(t, s, listening.Query{First: week.First, Last: week.Last, Player: "bedroom"}); one.Finished != 0 || one.Milliseconds != 10*listeningMinute ||
		one.Played[0].Reached != 1 || one.Played[0].Chapters != 3 {
		t.Fatalf("%+v", one)
	}
	if hidden := report(t, s, listening.Query{First: week.First, Last: week.Last, Player: "secret"}); hidden.Milliseconds != 0 || len(hidden.Played) != 0 {
		t.Fatal("a hidden player was reported")
	}
}

func TestListeningReportKeepsTheGiftEmbargo(t *testing.T) {
	t.Parallel()
	h := newListeningHarness(t)
	h.hidden = "Book"
	h.play(t, h.at(5, 19, 0), 10, "kitchen", "Book", "01")
	got := report(t, h.service(t), listening.Query{First: "2026-11-30", Last: "2026-12-06"})
	raw, err := json.Marshal(got)
	if err != nil || got.Milliseconds != 10*listeningMinute || len(got.Played) != 1 || !got.Played[0].Hidden {
		t.Fatalf("%v %+v", err, got)
	}
	if strings.Contains(string(raw), "Book") {
		t.Fatal("a card under the gift embargo was named", string(raw))
	}
}

func assertMatchesActivity(t *testing.T, h *listeningHarness, got listening.ListeningReport) {
	t.Helper()
	from, _ := listening.DayStart(got.First, h.zone)
	to, _ := listening.DayStart(listening.AddDays(got.Last, 1), h.zone)
	entries, err := h.store.PlayerReports(h.store.LibraryReportMetadata()).HistoryReport(t.Context(), history.Filter{From: from, To: to})
	if err != nil {
		t.Fatal(err)
	}
	activity := history.Summarize(entries, history.Filter{From: from, To: to}, h.zone)
	if activity.Milliseconds != got.Milliseconds || len(activity.Days) != len(got.Days) {
		t.Fatal("totals differ from Activity")
	}
	for i, day := range activity.Days {
		if got.Days[i].Day != day.Date || got.Days[i].Milliseconds != day.Milliseconds {
			t.Fatal("a day differs from Activity", day, got.Days[i])
		}
	}
}

func TestListeningTotalsOutliveHistoryAndExpireOnTheirOwn(t *testing.T) {
	t.Parallel()
	h := newListeningHarness(t)
	h.play(t, h.at(1, 19, 0), 10, "kitchen", "Book", "01")
	h.play(t, h.at(1, 19, 10), 10, "kitchen", "Book", "02")
	if err := h.service(t).Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := h.store.SaveHistory(t.Context(), nil, h.at(5, 0, 0).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	s := h.service(t) // a restart
	q := listening.Query{First: "2026-12-01", Last: "2026-12-31", Kind: listening.KindMonth}
	if got := report(t, s, q); got.Milliseconds != 20*listeningMinute || got.Finished != 1 || got.RowsCovered {
		t.Fatalf("%+v", got)
	}
	change := listening.ListeningSettingsChange{TotalsDays: 400, ExpectedDays: 1095}
	if _, err := s.Configure(t.Context(), change); err != listening.ErrConfirm {
		t.Fatal("shortening needs a confirmation", err)
	}
	change.ConfirmShortening = true
	if _, err := s.Configure(t.Context(), change); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Configure(t.Context(), listening.ListeningSettingsChange{TotalsDays: 364, ExpectedDays: 400, ConfirmShortening: true}); err != listening.ErrInvalid {
		t.Fatal("totals may not be kept shorter than History", err)
	}
	if _, err := s.Configure(t.Context(), listening.ListeningSettingsChange{Kind: "week", Cards: []string{"summary", "when"}}); err != nil {
		t.Fatal(err)
	}
	h.now = h.now.AddDate(0, 0, 420)
	s = h.service(t)
	if saved := s.Settings().Settings; saved.TotalsDays != 400 || len(saved.Week) != 2 {
		t.Fatalf("settings were lost: %+v", saved)
	}
	if got := report(t, s, q); got.Milliseconds != 0 || got.Finished != 0 {
		t.Fatalf("totals past their age remain: %+v", got)
	}
}

func TestListeningTimezoneChangeRebuildsDays(t *testing.T) {
	t.Parallel()
	h := newListeningHarness(t)
	h.play(t, h.at(1, 12, 0), 1, "kitchen", "Book", "01")
	h.play(t, h.at(3, 23, 30), 10, "kitchen", "Book", "01")
	s := h.service(t)
	q := listening.Query{First: "2026-12-03", Last: "2026-12-04"}
	if got := report(t, s, q); got.Days[0].Milliseconds != 10*listeningMinute {
		t.Fatalf("%+v", got.Days)
	}
	h.zone, h.now = time.FixedZone("Later", 3*3600), h.now.Add(time.Hour)
	if got := report(t, s, q); got.Days[0].Milliseconds != 0 || got.Days[1].Milliseconds != 10*listeningMinute {
		t.Fatalf("%+v", got.Days)
	}
}

func TestReviewNoticeOncePerPeriodWithListening(t *testing.T) {
	t.Parallel()
	h := newListeningHarness(t)
	h.play(t, h.at(5, 12, 0), 1, "kitchen", "Book", "01")
	for _, step := range []struct {
		day, hour int
		want      int
	}{{6, 21, 0}, {7, 7, 0}, {7, 8, 1}, {7, 9, 1}, {14, 9, 1}, {32, 9, 2}} {
		h.now = h.at(step.day, step.hour, 0)
		if err := h.service(t).Refresh(context.Background()); err != nil {
			t.Fatal(err)
		}
		if len(h.ready) != step.want {
			t.Fatalf("day %d %d:00: %v", step.day, step.hour, h.ready)
		}
	}
	if h.ready[0] != listening.KindWeek || h.ready[1] != listening.KindMonth {
		t.Fatal(h.ready)
	}
}

type oneChild struct{ answers []listeners.Heard }

func (o oneChild) HeardBetween(context.Context, time.Time, time.Time) ([]listeners.Heard, error) {
	return o.answers, nil
}

func (oneChild) LinkedPlayers(context.Context, int64) ([]string, error) {
	return []string{"bedroom"}, nil
}

// A saved answer decides; a row without one belongs to the children linked to its player.
func TestListeningReportForOneChild(t *testing.T) {
	t.Parallel()
	h := newListeningHarness(t)
	h.play(t, h.at(4, 10, 0), 10, "bedroom", "Book", "01") // linked
	h.play(t, h.at(5, 10, 0), 20, "kitchen", "Book", "02") // answered: this child
	h.play(t, h.at(5, 12, 0), 40, "bedroom", "Book", "03") // answered: another child
	h.play(t, h.at(5, 14, 0), 80, "kitchen", "Book", "03") // not linked
	id := func(player string, at time.Time) string { return fmt.Sprintf("%s-%d", player, at.UnixMilli()) }
	h.who = oneChild{answers: []listeners.Heard{{EntryID: id("kitchen", h.at(5, 10, 0)), Listeners: []int64{1, 2}}, {EntryID: id("bedroom", h.at(5, 12, 0)), Listeners: []int64{2}}}}
	s := h.service(t)
	got := report(t, s, listening.Query{First: "2026-11-30", Last: "2026-12-06", Kind: listening.KindWeek, Listener: 1})
	if got.Milliseconds != 30*listeningMinute || got.DaysListened != 2 || got.Finished != 1 || got.FirstPlays {
		t.Fatalf("%+v", got)
	}
	if _, err := s.Report(t.Context(), listening.Query{First: "2026-01-01", Last: "2026-12-31", Listener: 1}); !errors.Is(err, listening.ErrInvalid) {
		t.Fatal("a year of one child was allowed", err)
	}
}
