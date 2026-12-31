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
	"kitandbard/internal/library"
	"kitandbard/internal/modules"
	"kitandbard/internal/yoto"
)

type inspectorFake struct{ invalid bool }

func (*inspectorFake) Detail(_ context.Context, id string) (yoto.CardDetail, error) {
	if id != "CardA" {
		return yoto.CardDetail{}, library.ErrCardMissing
	}
	return yoto.CardDetail{Card: yoto.LibraryCard{ID: "CardA", Title: "Story", Kind: "official"}, Chapters: []yoto.CardChapter{}, Metadata: []yoto.CardAttribute{}, Revision: strings.Repeat("b", 64)}, nil
}
func (f *inspectorFake) ValidateSelection(_ context.Context, selection yoto.CardSelection) error {
	if !f.AllowStart(selection) {
		return library.ErrSelectionChanged
	}
	return nil
}
func (f *inspectorFake) AllowStart(selection yoto.CardSelection) bool {
	return !f.invalid && selection.CardID == "CardA" && selection.Revision == strings.Repeat("b", 64) && selection.ChapterKey == "chapter" && selection.TrackKey == "track"
}

func inspectorFixture(t *testing.T, mode string, command PlayerCommander) (*accountFixture, *inspectorFake, *PlayerEvents) {
	t.Helper()
	f, events := commandFixture(t, mode, command)
	inspector := &inspectorFake{}
	var err error
	f.srv, err = New(Options{Logger: slog.New(slog.DiscardHandler), Web: builtApp(), Security: SecurityOptions{PublicURL: "http://example.com"},
		Accounts: &AccountOptions{Modules: modules.Players, AuthMode: mode, Local: f.local, Vault: f.vault, Now: time.Now, Random: rand.Reader, Players: events, Commands: command, Library: &testLibrary{}, Inspector: inspector}})
	if err != nil {
		t.Fatal(err)
	}
	return f, inspector, events
}

func TestCardInspectorRequiresMembershipAndPassesExactSelectionOnce(t *testing.T) {
	var calls atomic.Int32
	f, inspector, _ := inspectorFixture(t, "none", commandFunc(func(_ context.Context, id string, request actor.ControlRequest) error {
		calls.Add(1)
		if id != "invented" || request.Action != "card_start" || request.Start.CardID != "CardA" || request.Start.ChapterKey != "chapter" || request.Start.TrackKey != "track" {
			t.Error("wrong playback selection")
		}
		return nil
	}))
	if w := f.request(t, "GET", "/api/v1/cards/Other", ""); w.Code != 404 {
		t.Fatal("foreign card exposed")
	}
	w := f.request(t, "GET", "/api/v1/cards/CardA", "")
	var detail yoto.CardDetail
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &detail) != nil || detail.Card.Title != "Story" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("invalid card detail response")
	}
	body := `{"player_id":"invented","control_revision":"` + strings.Repeat("a", 64) + `","detail_revision":"` + strings.Repeat("b", 64) + `","chapter_key":"chapter","track_key":"track"}`
	w = f.request(t, "POST", "/api/v1/cards/CardA/play", body)
	if w.Code != 202 || strings.TrimSpace(w.Body.String()) != `{"status":"sent"}` || calls.Load() != 1 {
		t.Fatal("card handoff failed")
	}
	assertCardSelectionRejections(t, f, inspector, &calls, body)
}

func assertCardSelectionRejections(t *testing.T, f *accountFixture, inspector *inspectorFake, calls *atomic.Int32, body string) {
	t.Helper()
	inspector.invalid = true
	if w := f.request(t, "POST", "/api/v1/cards/CardA/play", body); w.Code != 409 || calls.Load() != 1 {
		t.Fatal("changed metadata dispatched")
	}
	for _, invalid := range []string{strings.Replace(body, `"track"`, `""`, 1), strings.Replace(body, `"invented"`, `"hidden"`, 1), strings.TrimSuffix(body, "}") + `,"uri":"https://evil.test"}`} {
		if w := f.request(t, "POST", "/api/v1/cards/CardA/play", invalid); w.Code == 202 || calls.Load() != 1 {
			t.Fatal("invalid request reached player")
		}
	}
}

func TestCardInspectorRequiresAdminAndProtectsMutations(t *testing.T) {
	f, _, _ := inspectorFixture(t, "admin", commandFunc(func(context.Context, string, actor.ControlRequest) error {
		t.Fatal("unauthenticated command dispatched")
		return nil
	}))
	if w := f.request(t, "GET", "/api/v1/cards/CardA", ""); w.Code != 401 {
		t.Fatal("card bypassed admin")
	}
	if w := f.request(t, "POST", "/api/v1/cards/CardA/play", "{}"); w.Code != 401 {
		t.Fatal("play bypassed admin")
	}
}
