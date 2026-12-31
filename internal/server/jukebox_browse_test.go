package server

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"kitandbard/internal/actor"
	"kitandbard/internal/apikey"
	"kitandbard/internal/library"
	"kitandbard/internal/listeners"
)

// browsingLibrary adds the Library's own favourites and archive marks to the jukebox library.
type browsingLibrary struct{ jukeboxLibrary }

func (browsingLibrary) Annotations(context.Context) (library.Annotations, error) {
	return library.Annotations{Cards: []library.AnnotationSummary{{CardID: "CardA", Pinned: true}, {CardID: "CardB", Visibility: "archived"}}}, nil
}
func (browsingLibrary) Annotation(context.Context, string) (library.Annotation, error) {
	return library.Annotation{}, nil
}
func (browsingLibrary) SaveAnnotation(_ context.Context, a library.Annotation) (library.Annotation, error) {
	return a, nil
}

// jukeboxListeners has Ellie on the jukebox's player, Sam on another one and Kim on none.
type jukeboxListeners struct{}

func (jukeboxListeners) Overview(context.Context) (listeners.Overview, error) {
	return listeners.Overview{
		Listeners: []listeners.Listener{
			{ID: 1, Name: "Ellie", Colour: "purple", Players: []string{"invented", "other"}},
			{ID: 2, Name: "Sam", Players: []string{"other"}},
			{ID: 3, Name: "Kim", Players: []string{}},
		},
		Cards: []listeners.ListenerCard{{CardID: "CardA", Listeners: []int64{1, 2}, Stars: 4}, {CardID: "CardH", Listeners: []int64{1}, Stars: 5}},
	}, nil
}
func (jukeboxListeners) Create(_ context.Context, l listeners.Listener) (listeners.Listener, error) {
	return l, nil
}
func (jukeboxListeners) Update(_ context.Context, l listeners.Listener) (listeners.Listener, error) {
	return l, nil
}
func (jukeboxListeners) Delete(context.Context, int64) error { return nil }
func (jukeboxListeners) SaveCard(_ context.Context, c listeners.ListenerCard) (listeners.ListenerCard, error) {
	return c, nil
}

func browsingState(t *testing.T, edit func(*apikey.Key)) JukeboxState {
	t.Helper()
	f, store, _ := keyFixtureWith(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }), func(o *AccountOptions) {
		o.Library, o.Listeners = browsingLibrary{}, jukeboxListeners{}
	})
	store.mu.Lock()
	edit(&store.j)
	store.mu.Unlock()
	w := heraldRequest(t, f, heraldCall{"GET", "/api/herald/v1/jukebox/state", "", keySecret, ""})
	var state JukeboxState
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &state) != nil {
		t.Fatal(w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), "CardH") {
		t.Fatal("an embargoed card reached the jukebox with its favourites", w.Body)
	}
	return state
}

func names(people []HeraldPerson) []string {
	out := []string{}
	for _, p := range people {
		out = append(out, p.Name)
	}
	return out
}

// The jukebox shows the people its configuration allows, with only its own players, and
// each card's favourites only for those people.
func TestJukeboxShowsTheConfiguredPeople(t *testing.T) {
	linked := browsingState(t, func(j *apikey.Key) { j.People = apikey.PeopleAll })
	if got := names(linked.People); !slices.Equal(got, []string{"Ellie", "Sam", "Kim"}) || !slices.Equal(linked.People[0].Players, []string{"invented"}) ||
		len(linked.People[1].Players) != 0 {
		t.Fatal("everyone, with only the jukebox's players", linked.People)
	}
	card := linked.Cards[0]
	if card.ID != "CardA" || !card.Favourite || card.Stars != 4 || !slices.Equal(card.People, []int64{1, 2}) {
		t.Fatal("a card's favourites were not the Library's, or named someone not shown", card)
	}
	chosen := browsingState(t, func(j *apikey.Key) { j.People, j.PeopleIDs = apikey.PeopleChosen, []int64{2, 3} })
	if got := names(chosen.People); !slices.Equal(got, []string{"Sam", "Kim"}) || !slices.Equal(chosen.Cards[0].People, []int64{2}) {
		t.Fatal("chosen people", chosen.People, chosen.Cards[0])
	}
	none := browsingState(t, func(j *apikey.Key) { j.People = apikey.PeopleNone })
	if len(none.People) != 0 || len(none.Cards[0].People) != 0 || none.Theme != "system" {
		t.Fatal("people shown when none were allowed", none)
	}
	themed := browsingState(t, func(j *apikey.Key) { j.Theme = "dim" })
	if themed.Theme != "dim" {
		t.Fatal("theme", themed.Theme)
	}
}

// A player with no card in can still start one, even though pause and skip have nothing to act
// on: the jukebox sends the same facts the player page uses.
func TestJukeboxIdlePlayerCanStartACard(t *testing.T) {
	f, store, _ := keyFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }))
	night, limit := false, int64(9)
	step := int64(9)
	store.events.Publish(PlayerList{Status: "ready", Players: []PlayerView{{ID: "invented", Name: "Purple", Connection: "online", Playback: "paused",
		CardPresence: "unknown", ControlRevision: strings.Repeat("a", 64), CardStartControllable: true, VolumeStep: &step, VolumeMax: &limit, DayMode: &night}}})
	w := heraldRequest(t, f, heraldCall{"GET", "/api/herald/v1/jukebox/state", "", keySecret, ""})
	var state JukeboxState
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &state) != nil || len(state.Players) != 1 {
		t.Fatal(w.Code, w.Body)
	}
	p := state.Players[0]
	if !p.Commandable || !p.CanStartCard || p.CanControlPlayback || p.CanControl || p.VolumeMax == nil || *p.VolumeMax != 9 || p.DayMode == nil || *p.DayMode {
		t.Fatal("control facts", w.Body)
	}
	if w := heraldRequest(t, f, heraldCall{"POST", "/api/herald/v1/players/invented/commands", `{"action":"play","card_id":"CardA"}`, keySecret, ""}); w.Code != 202 {
		t.Fatal("an idle player refused a card", w.Code, w.Body)
	}
}
