package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"kitandbard/internal/actor"
	"kitandbard/internal/apikey"
)

func heraldFixture(t *testing.T, permissions ...string) (*accountFixture, *fakeKeys) {
	t.Helper()
	f, store, _ := keyFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }))
	store.mu.Lock()
	store.j.Permissions, store.j.Preset = permissions, apikey.PresetCustom
	store.mu.Unlock()
	return f, store
}

func heraldGet(t *testing.T, f *accountFixture, path string, into any) int {
	t.Helper()
	w := heraldRequest(t, f, heraldCall{"GET", "/api/herald/v1" + path, "", keySecret, ""})
	if w.Code == http.StatusOK && into != nil {
		if err := json.Unmarshal(w.Body.Bytes(), into); err != nil {
			t.Fatal(path, err, w.Body)
		}
	}
	return w.Code
}

// Each route needs its own permission; a key learns what it may do from /key.
func TestHeraldRoutesNeedTheirPermission(t *testing.T) {
	f, _ := heraldFixture(t, apikey.PermPlayersRead)
	var key HeraldKey
	if code := heraldGet(t, f, "/key", &key); code != 200 || key.Name != "Kitchen" || len(key.Permissions) != 1 || !key.Open {
		t.Fatal("key", code, key)
	}
	var players HeraldPlayers
	if code := heraldGet(t, f, "/players", &players); code != 200 || len(players.Players) != 1 || players.Players[0].ID != "invented" {
		t.Fatal("players", code, players)
	}
	if players.Players[0].Cover != "" {
		t.Fatal("a key without cards.read was given a cover")
	}
	if code := heraldGet(t, f, "/players/other", nil); code != http.StatusNotFound {
		t.Fatal("a player outside the key was shown", code)
	}
	for _, path := range []string{"/cards", "/cards/CardA", "/cards/popular", "/people", "/jukebox/state"} {
		if code := heraldGet(t, f, path, nil); code != http.StatusForbidden {
			t.Fatal(path, "answered without its permission", code)
		}
	}
	if w := heraldRequest(t, f, heraldCall{"POST", "/api/herald/v1/players/invented/commands", `{"action":"pause"}`, keySecret, ""}); w.Code != http.StatusForbidden ||
		!strings.Contains(w.Body.String(), "control_off") {
		t.Fatal("a command ran without its permission", w.Code, w.Body)
	}
}

// Which child likes a card is a profile detail: only a key with people.read sees it.
func TestHeraldCardsHideFavouritesWithoutPeople(t *testing.T) {
	f, _ := heraldFixture(t, apikey.PermCardsRead)
	var cards HeraldCards
	if code := heraldGet(t, f, "/cards", &cards); code != 200 || len(cards.Cards) == 0 {
		t.Fatal("cards", code, cards)
	}
	for _, card := range cards.Cards {
		if len(card.People) != 0 || !strings.HasPrefix(card.Cover, heraldPrefix+"art/") && card.Cover != "" {
			t.Fatal("card", card)
		}
	}
}
