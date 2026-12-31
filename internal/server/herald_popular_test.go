package server

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/history"
	"kitandbard/internal/listeners"
	"kitandbard/internal/yoto"
)

// Most popular counts time listened in the last 30 days. A person's listening is what
// a parent marked as theirs, plus unmarked sessions on their players, as Who listened guesses.
func TestPopularCards(t *testing.T) {
	now := time.UnixMilli(10_000_000)
	entries := []history.Entry{
		{ID: "e1", PlayerID: "p1", CardID: "A", StartedAt: 1_000_000, EndedAt: 1_600_000}, // 10 minutes on p1
		{ID: "e2", PlayerID: "p2", CardID: "B", StartedAt: 2_000_000, EndedAt: 2_300_000}, // 5 minutes on p2, marked as person 7's
		{ID: "e3", PlayerID: "p1", CardID: "C", StartedAt: 3_000_000, EndedAt: 4_200_000}, // 20 minutes on p1, marked as someone else's
		{ID: "e4", PlayerID: "p1", CardID: "B", StartedAt: 9_900_000},                     // still playing: counts up to now
		{ID: "e5", PlayerID: "p1", CardID: "H", StartedAt: 1_000_000, EndedAt: 9_000_000}, // not on this jukebox
	}
	heard := map[string][]int64{"e2": {7}, "e3": {8}}
	allowed := map[string]bool{"A": true, "B": true, "C": true}
	if got := popularCards(entries, heard, popularScope{}, allowed, now); !slices.Equal(got, []string{"C", "A", "B"}) {
		t.Fatal("household", got)
	}
	if got := popularCards(entries, heard, popularScope{person: 7, players: []string{"p1"}}, allowed, now); !slices.Equal(got, []string{"A", "B"}) {
		t.Fatal("a person's own and guessed listening", got)
	}
	if got := popularCards(nil, nil, popularScope{}, allowed, now); len(got) != 0 {
		t.Fatal("nothing played", got)
	}
	// Last played: by the latest start, with the same people rules.
	if got := recentCards(entries, heard, popularScope{}, allowed); !slices.Equal(got, []string{"B", "C", "A"}) {
		t.Fatal("household recent", got)
	}
	if got := recentCards(entries, heard, popularScope{person: 7, players: []string{"p1"}}, allowed); !slices.Equal(got, []string{"B", "A"}) {
		t.Fatal("a person's recent", got)
	}
}

// fakeHistory answers the jukebox's 30-day read, and records what it was asked.
type fakeHistory struct {
	entries []history.Entry
	asked   *history.Filter
}

func (f fakeHistory) History(context.Context, history.Filter) (history.Page, error) {
	return history.Page{}, nil
}
func (f fakeHistory) HistoryReport(_ context.Context, filter history.Filter) ([]history.Entry, error) {
	*f.asked = filter
	return f.entries, nil
}

type popularHeard struct{ heard []listeners.Heard }

func (f popularHeard) HeardBetween(context.Context, time.Time, time.Time) ([]listeners.Heard, error) {
	return f.heard, nil
}
func (popularHeard) SaveHeard(context.Context, []string, []int64, time.Time) error { return nil }

func TestJukeboxPopularRoute(t *testing.T) {
	asked := history.Filter{}
	f, _, _ := keyFixtureWith(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }), func(o *AccountOptions) {
		o.Library, o.Listeners = browsingLibrary{}, jukeboxListeners{}
		o.History = fakeHistory{asked: &asked, entries: []history.Entry{
			{ID: "e1", PlayerID: "invented", CardID: "CardA", StartedAt: 1, EndedAt: 2},
			{ID: "e2", PlayerID: "invented", CardID: "CardH", StartedAt: 1, EndedAt: 99_999},
		}}
		o.Heard = popularHeard{heard: []listeners.Heard{{EntryID: "e1", Listeners: []int64{2}}}}
	})
	popular := func(query string) (int, []string) {
		w := heraldRequest(t, f, heraldCall{"GET", "/api/herald/v1/cards/popular" + query, "", keySecret, ""})
		var out HeraldPopular
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		if !slices.Equal(out.Recent, out.Cards) {
			t.Fatal("one card played: Last played and Most popular agree", out)
		}
		return w.Code, out.Cards
	}
	if code, cards := popular(""); code != 200 || !slices.Equal(cards, []string{"CardA"}) {
		t.Fatal("household, without the embargoed card", code, cards)
	}
	if code, _ := popular("?player=invented"); code != 200 || asked.Player != "invented" || asked.To-asked.From != popularWindow.Milliseconds() {
		t.Fatal("player scope or window", code, asked)
	}
	if code, cards := popular("?person=1"); code != 200 || len(cards) != 0 {
		t.Fatal("Ellie did not hear e1: a parent marked it as Sam's", code, cards)
	}
	if code, cards := popular("?person=2"); code != 200 || !slices.Equal(cards, []string{"CardA"}) {
		t.Fatal("Sam's marked listening", code, cards)
	}
	for _, query := range []string{"?player=other", "?person=99", "?person=x"} {
		if code, _ := popular(query); code != 404 {
			t.Fatal("a scope outside the jukebox was answered", query, code)
		}
	}
}

type iconArtwork struct{ jukeboxArtwork }

func (iconArtwork) Read(context.Context, string) ([]byte, string, error) {
	return []byte("icon"), "image/png", nil
}

// URL caches only Yoto's icon address, as the real artwork cache would.
func (iconArtwork) URL(raw, _ string) string {
	if raw != yotoIcon {
		return ""
	}
	return "/api/v1/artwork/" + strings.Repeat("i", 64)
}

const yotoIcon = "https://media-secure-v2.api.yotoplay.com/icons/abcdefgh123"

// Chapter icons come through the jukebox's art pass, only for its own cards' chapters.
func TestJukeboxChapterIcons(t *testing.T) {
	// Card details carry Yoto's own icon address; the jukebox serves the cached copy.
	icon := yotoIcon
	length := int64(60)
	f, store, _ := keyFixtureWith(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }), func(o *AccountOptions) {
		o.Artwork = iconArtwork{}
		o.Inspector = &navigationInspector{detail: yoto.CardDetail{Card: yoto.LibraryCard{ID: "CardA"}, ContentsAvailable: true, Revision: strings.Repeat("b", 64),
			Chapters: []yoto.CardChapter{{Key: "01", Title: "One", Tracks: []yoto.CardTrack{{Key: "t", IconURL: icon, Duration: &length}}}}}}
	})
	w := heraldRequest(t, f, heraldCall{"GET", "/api/herald/v1/cards/CardA", "", keySecret, ""})
	var detail HeraldCardDetail
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &detail) != nil || len(detail.Chapters) != 1 {
		t.Fatal(w.Code, w.Body)
	}
	want := "/api/herald/v1/icon/" + store.j.ArtPass() + "/CardA/" + strings.Repeat("i", 64)
	if detail.Chapters[0].Icon != want {
		t.Fatal("chapter icon address", detail.Chapters[0].Icon)
	}
	if w := heraldRequest(t, f, heraldCall{"GET", want, "", "", ""}); w.Code != 200 || w.Body.String() != "icon" {
		t.Fatal("icon not served", w.Code)
	}
	for _, path := range []string{
		"/api/herald/v1/icon/" + store.j.ArtPass() + "/CardA/" + strings.Repeat("j", 64),
		"/api/herald/v1/icon/" + store.j.ArtPass() + "/CardH/" + strings.Repeat("i", 64),
		"/api/herald/v1/icon/wrong-pass/CardA/" + strings.Repeat("i", 64),
	} {
		if w := heraldRequest(t, f, heraldCall{"GET", path, "", "", ""}); w.Code != 404 {
			t.Fatal("an icon outside the jukebox was served", path, w.Code)
		}
	}
}
