package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/bookmarks"
	"kitandbard/internal/modules"
	"kitandbard/internal/yoto"
)

type positionInspector struct{}

func (positionInspector) Detail(context.Context, string) (yoto.CardDetail, error) {
	length := int64(300)
	return yoto.CardDetail{Card: yoto.LibraryCard{ID: "CardA"}, Revision: strings.Repeat("b", 64), ContentsAvailable: true, Chapters: []yoto.CardChapter{{Key: "c", Tracks: []yoto.CardTrack{{Key: "t", Duration: &length}}}}}, nil
}
func (positionInspector) AllowStart(s yoto.CardSelection) bool {
	return s.SecondsIn != nil && *s.SecondsIn >= 0 && *s.SecondsIn < 300
}
func (p positionInspector) ValidateSelection(_ context.Context, s yoto.CardSelection) error {
	if !p.AllowStart(s) {
		return bookmarks.ErrUnavailable
	}
	return nil
}

func positionFixture(t *testing.T, mode string, commander PlayerCommander) *accountFixture {
	t.Helper()
	f, events := shortcutFixture(t, mode, commander)
	var err error
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"}, Accounts: &AccountOptions{Modules: modules.Players, AuthMode: mode, Local: f.local, Vault: f.vault, Now: func() time.Time { return time.UnixMilli(1000) }, Random: rand.Reader, Players: events, Commands: commander, Inspector: positionInspector{}, Library: shortcutLibrary{}, Shortcuts: f.store.PlayerCards(f.store.LibraryAdmission()), Bookmarks: f.store.PlayerCards(f.store.LibraryAdmission())}})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func positionBody(start bool) string {
	id, at := "saved", int64(2000)
	if start {
		id, at = "", 0
	}
	value := BookmarkPlayRequest{PlayerID: "invented", ControlRevision: strings.Repeat("a", 64), DetailRevision: strings.Repeat("b", 64), PointID: id, ObservedAt: at, StartOver: start}
	data, _ := json.Marshal(value)
	return string(data)
}

func TestBookmarkRoutesUseServerSavedOffsetAndKeepRecoveryOnStartOver(t *testing.T) {
	var calls atomic.Int32
	f := positionFixture(t, "none", commandFunc(func(_ context.Context, id string, r actor.ControlRequest) error {
		count := calls.Add(1)
		want := 123
		if count == 2 {
			want = 0
		}
		if id != "invented" || r.Start.SecondsIn == nil || *r.Start.SecondsIn != want || r.Start.ChapterKey != "c" || r.Start.TrackKey != "t" {
			t.Error("wrong saved offset")
		}
		return nil
	}))
	if w := f.request(t, "PUT", "/api/v1/cards/CardA/bookmark", `{"enabled":true,"revision":0}`); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	if err := f.store.PlayerCards(f.store.LibraryAdmission()).SaveBookmarkObservations(t.Context(), []bookmarks.Point{{ID: "saved", CardID: "CardA", PlayerID: "invented", ChapterKey: "c", TrackKey: "t", Position: 123, ObservedAt: 2000}}); err != nil {
		t.Fatal(err)
	}
	for _, restart := range []bool{false, true} {
		if w := f.request(t, "POST", "/api/v1/cards/CardA/bookmark/play", positionBody(restart)); w.Code != 202 {
			t.Fatal(w.Code, w.Body)
		}
	}
	view, err := f.store.PlayerCards(f.store.LibraryAdmission()).Bookmark(t.Context(), "CardA")
	if err != nil || len(view.Points) != 1 || view.Points[0].Position != 123 {
		t.Fatal("sending start-over cleared backup", view, err)
	}
	if calls.Load() != 2 {
		t.Fatal(calls.Load())
	}
}

func TestBookmarkRoutesRejectStaleDisabledForeignAndUnprotectedRequests(t *testing.T) {
	f := positionFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error {
		t.Error("rejected bookmark dispatched")
		return nil
	}))
	if w := f.request(t, "POST", "/api/v1/cards/CardA/bookmark/play", positionBody(false)); w.Code != 409 {
		t.Fatal(w.Code, w.Body)
	}
	if w := f.request(t, "PUT", "/api/v1/cards/CardA/bookmark", `{"enabled":true,"revision":0}`); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := f.request(t, "PUT", "/api/v1/cards/CardA/bookmark", `{"enabled":false,"revision":0}`); w.Code != 409 {
		t.Fatal("stale settings accepted", w.Code)
	}
	if w := f.request(t, "GET", "/api/v1/cards/Other/bookmark", ""); w.Code != 404 {
		t.Fatal("foreign bookmark exposed", w.Code)
	}
	for _, body := range []string{positionBody(false), strings.TrimSuffix(positionBody(false), "}") + `,"seconds_in":99}`, strings.Replace(positionBody(true), strings.Repeat("b", 64), strings.Repeat("c", 64), 1)} {
		if w := f.request(t, "POST", "/api/v1/cards/CardA/bookmark/play", body); w.Code < 400 {
			t.Fatal(w.Code, w.Body)
		}
	}
	admin := positionFixture(t, "admin", nil)
	if w := admin.request(t, "GET", "/api/v1/cards/CardA/bookmark", ""); w.Code != 401 {
		t.Fatal("admin boundary missing", w.Code)
	}
}
