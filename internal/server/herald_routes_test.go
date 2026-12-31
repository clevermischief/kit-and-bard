package server

import (
	"bufio"
	"context"
	"encoding/json"
	"kitandbard/internal/commandlog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/apikey"
	"kitandbard/internal/artwork"
	"kitandbard/internal/library"
	"kitandbard/internal/yoto"
)

var keySecret = strings.Repeat("s", apikey.SecretLength)

type fakeKeys struct {
	mu       sync.Mutex
	j        apikey.Key
	commands *memoryCommands // the fixture's command log
	events   *PlayerEvents   // the fixture's player updates, for a test to publish more
}

// memoryCommands is a command log kept in memory, oldest first.
type memoryCommands struct {
	mu      sync.Mutex
	entries []commandlog.CommandEntry
}

func (m *memoryCommands) AddCommand(_ context.Context, e commandlog.CommandEntry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e.ID = int64(len(m.entries) + 1)
	m.entries = append(m.entries, e)
	return nil
}
func (m *memoryCommands) Commands(context.Context, commandlog.Filter) ([]commandlog.CommandEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]commandlog.CommandEntry(nil), m.entries...), nil
}
func (m *memoryCommands) PruneCommands(context.Context, int64) error { return nil }
func (m *memoryCommands) list() []commandlog.CommandEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]commandlog.CommandEntry(nil), m.entries...)
}

// jukeboxKeyPermissions is a jukebox key holding the given player controls.
func jukeboxKeyPermissions(controls ...string) []string {
	return append([]string{apikey.PermPlayersRead, apikey.PermCardsRead, apikey.PermPeopleRead, apikey.PermPageJukebox}, controls...)
}

func (f *fakeKeys) Authenticate(_ context.Context, secret, _ string) (apikey.Key, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if secret != keySecret {
		return apikey.Key{}, apikey.ErrNotFound
	}
	return f.j, nil
}
func (f *fakeKeys) ArtAccess(_ context.Context, pass string) (apikey.Key, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if pass != f.j.ArtPass() {
		return apikey.Key{}, apikey.ErrNotFound
	}
	return f.j, nil
}
func (f *fakeKeys) List(context.Context) ([]apikey.Key, error) {
	return []apikey.Key{f.j}, nil
}
func (f *fakeKeys) Create(context.Context, apikey.Key) (apikey.Key, string, error) {
	return f.j, keySecret, nil
}
func (f *fakeKeys) Update(_ context.Context, j apikey.Key) (apikey.Key, error) {
	return j, nil
}
func (f *fakeKeys) Rotate(context.Context, int64) (apikey.Key, string, error) {
	return f.j, keySecret, nil
}
func (f *fakeKeys) Delete(context.Context, int64) error { return nil }

type jukeboxArtwork struct{ fakeArtwork }

func (jukeboxArtwork) Tile(context.Context, string) ([]byte, string, error) {
	return []byte("tile"), "image/webp", nil
}

// jukeboxLibrary also returns an embargoed card among the cards, as a library that forgot
// its own filter would, so the jukebox's own check is what keeps it out.
type jukeboxLibrary struct{}

func (jukeboxLibrary) Current(context.Context) (library.Snapshot, error) {
	return library.Snapshot{Cards: []yoto.LibraryCard{
		{ID: "CardA", Title: "Allowed", CoverURL: "/api/v1/artwork/" + strings.Repeat("c", 64) + "/" + artwork.TileVariant},
		{ID: "CardB", Title: "Not on this jukebox", CoverURL: "https://cdn.yoto.io/b.png"},
		{ID: "CardH", Title: embargoedTitle, CoverURL: "/api/v1/artwork/" + strings.Repeat("e", 64) + "/" + artwork.TileVariant},
	}, QuarantineEnabled: true, Held: []library.QuarantinedCard{{Gift: library.GiftRef{ID: "CardH", FirstSeen: 1}}}}, nil
}
func (jukeboxLibrary) GiftHidden(id string) bool { return id == "CardH" }
func (jukeboxLibrary) Sync(ctx context.Context) (library.Snapshot, error) {
	return jukeboxLibrary{}.Current(ctx)
}

func keyFixture(t *testing.T, mode string, command PlayerCommander) (*accountFixture, *fakeKeys, *[]string) {
	t.Helper()
	return keyFixtureWith(t, mode, command, nil)
}

// keyFixtureWith lets a test change the options too, such as the library or profiles.
func keyFixtureWith(t *testing.T, mode string, command PlayerCommander, edit func(*AccountOptions)) (*accountFixture, *fakeKeys, *[]string) {
	t.Helper()
	store := &fakeKeys{j: apikey.Key{ID: 7, Name: "Kitchen", Players: []string{"invented"}, Cards: []string{"CardA"}, Permissions: jukeboxKeyPermissions(apikey.AllControls()...),
		Schedule: []apikey.Opening{}, Origins: []string{}, Revision: 1, SecretHash: strings.Repeat("h", 64)}, commands: &memoryCommands{}}
	log, err := commandlog.New(store.commands, func() time.Time { return time.UnixMilli(1800000000000) }, func(string) string { return "Purple" })
	if err != nil {
		t.Fatal(err)
	}
	if command != nil {
		command = commandlog.Commander{Next: command.Command, Log: log}
	}
	var parents []string
	length := int64(120)
	inspector := &navigationInspector{detail: yoto.CardDetail{Card: yoto.LibraryCard{ID: "CardA"}, ContentsAvailable: true, Revision: strings.Repeat("b", 64),
		Chapters: []yoto.CardChapter{{Key: "current", Title: "One", Tracks: []yoto.CardTrack{{Key: "one", Duration: &length}}}}}}
	f, events := editedCommandFixture(t, mode, command, func(o *AccountOptions) {
		o.Keys, o.Library, o.Inspector, o.Artwork, o.CommandLog = store, jukeboxLibrary{}, inspector, jukeboxArtwork{}, log
		o.ParentCommand = func(_ context.Context, id, _ string) { parents = append(parents, id) }
		if edit != nil {
			edit(o)
		}
	})
	store.events = events
	events.Publish(PlayerList{Status: "ready", Players: []PlayerView{
		{ID: "invented", Name: "Purple", Connection: "online", Playback: "playing", CardPresence: "remote", ControlRevision: strings.Repeat("a", 64),
			PlaybackControllable: true, CardStartControllable: true, ActiveCardID: "CardA", ActiveChapterKey: "current", ActiveTrackKey: "one"},
		{ID: "other", Name: "Not on this jukebox", Connection: "online", ControlRevision: strings.Repeat("a", 64)},
	}})
	return f, store, &parents
}

type heraldCall struct{ method, path, body, secret, origin string }

func heraldRequest(t *testing.T, f *accountFixture, c heraldCall) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), c.method, "http://example.com"+c.path, strings.NewReader(c.body))
	r.Header.Set("Content-Type", "application/json")
	if c.origin != "" {
		r.Header.Set("Origin", c.origin)
		r.Header.Set("Sec-Fetch-Site", "cross-site")
	}
	if c.secret != "" {
		r.Header.Set("Authorization", "Bearer "+c.secret)
	}
	w := httptest.NewRecorder()
	f.srv.Handler.ServeHTTP(w, r)
	return w
}

func TestJukeboxStateShowsOnlyItsPlayersAndCards(t *testing.T) {
	f, store, _ := keyFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }))
	w := heraldRequest(t, f, heraldCall{"GET", "/api/herald/v1/jukebox/state", "", keySecret, "http://dash.lan"})
	var state JukeboxState
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &state) != nil {
		t.Fatal(w.Code, w.Body)
	}
	if len(state.Players) != 1 || state.Players[0].ID != "invented" || len(state.Cards) != 1 || state.Cards[0].ID != "CardA" || !state.Open {
		t.Fatal("scope leaked", w.Body)
	}
	if want := "/api/herald/v1/art/" + store.j.ArtPass() + "/" + strings.Repeat("c", 64); state.Cards[0].Cover != want || state.Players[0].Cover != want {
		t.Fatal("cover not served through the jukebox", w.Body)
	}
	if strings.Contains(w.Body.String(), store.j.SecretHash) {
		t.Fatal("the stored secret hash reached the jukebox", w.Body)
	}
	if strings.Contains(w.Body.String(), "yoto.io") || strings.Contains(w.Body.String(), "control_revision") {
		t.Fatal("jukebox state carries upstream addresses or control details", w.Body)
	}
	if w.Header().Get("Access-Control-Allow-Origin") != "http://dash.lan" || w.Header().Get("Set-Cookie") != "" {
		t.Fatal(w.Header())
	}
}

func TestJukeboxSecretsAreRequiredAndThrottled(t *testing.T) {
	f, _, _ := keyFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }))
	if w := heraldRequest(t, f, heraldCall{"GET", "/api/herald/v1/jukebox/state", "", "", ""}); w.Code != 401 {
		t.Fatal(w.Code)
	}
	for range keyFailureLimit {
		heraldRequest(t, f, heraldCall{"GET", "/api/herald/v1/jukebox/state", "", strings.Repeat("x", apikey.SecretLength), ""})
	}
	if w := heraldRequest(t, f, heraldCall{"GET", "/api/herald/v1/jukebox/state", "", keySecret, ""}); w.Code != 429 {
		t.Fatal("wrong secrets not throttled", w.Code)
	}
}

func TestJukeboxCommandsStayInScope(t *testing.T) {
	var sent []actor.ControlRequest
	f, store, parents := keyFixture(t, "none", commandFunc(func(_ context.Context, _ string, request actor.ControlRequest) error {
		sent = append(sent, request)
		return nil
	}))
	path := "/api/herald/v1/players/invented/commands"
	for _, step := range []struct {
		path, body string
		code       int
	}{
		{path, `{"action":"play","card_id":"CardA","chapter_key":"current"}`, 202},
		{path, `{"action":"play","card_id":"CardB"}`, 404},
		{"/api/herald/v1/players/other/commands", `{"action":"pause"}`, 404},
		{path, `{"action":"pause","card_id":"CardA"}`, 400},
		{path, `{"action":"night_light"}`, 400},
		{path, `{"action":"volume_set","level":17}`, 400},
		{path, `{"action":"previous"}`, 202},
		{path, `{"action":"play","card_id":"CardA","person_id":7}`, 202},
		{path, `{"action":"pause","person_id":7}`, 400},
		{path, `{"action":"play","card_id":"CardA","person_id":-1}`, 404},
	} {
		if w := heraldRequest(t, f, heraldCall{"POST", step.path, step.body, keySecret, "http://dash.lan"}); w.Code != step.code {
			t.Fatal(step.body, w.Code, w.Body)
		}
	}
	if len(sent) != 3 || sent[0].Action != "card_start" || sent[0].Revision != strings.Repeat("a", 64) || sent[0].Start.TrackKey != "one" || sent[1].Action != "card_navigate" {
		t.Fatal(sent)
	}
	// The child chosen under Who's listening goes with the play, for Who listened.
	if sent[0].Listener != 0 || sent[2].Action != "card_start" || sent[2].Listener != 7 {
		t.Fatal("listener", sent)
	}
	if len(*parents) != 0 {
		t.Fatal("a jukebox press must count as the child's choice, not a parent's", *parents)
	}
	assertJukeboxPressesLogged(t, store.commands.list())
}

// Every press is in the command log under the jukebox's name, the refused ones too.
func assertJukeboxPressesLogged(t *testing.T, logged []commandlog.CommandEntry) {
	t.Helper()
	if len(logged) != 10 || logged[0].Result != "sent" || logged[0].Action != "card_start" || logged[1].Result != "card_not_allowed" ||
		logged[3].Result != "invalid_command" || logged[0].Source.Kind != commandlog.KindJukebox || logged[0].Source.Name != "Kitchen" {
		t.Fatal(logged)
	}
}

func TestJukeboxSwitchesScheduleOriginsAndRate(t *testing.T) {
	f, store, _ := keyFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }))
	path := "/api/herald/v1/players/invented/commands"
	store.j.Permissions = jukeboxKeyPermissions(apikey.ControlPlay)
	if w := heraldRequest(t, f, heraldCall{"POST", path, `{"action":"stop"}`, keySecret, ""}); w.Code != 403 {
		t.Fatal("control switched off still works", w.Code)
	}
	store.j.Permissions, store.j.Paused = jukeboxKeyPermissions(apikey.AllControls()...), true
	if w := heraldRequest(t, f, heraldCall{"POST", path, `{"action":"stop"}`, keySecret, ""}); w.Code != 409 || !strings.Contains(w.Body.String(), "key_paused") {
		t.Fatal(w.Code, w.Body)
	}
	store.j.Paused, store.j.Origins = false, []string{"http://dash.lan"}
	if w := heraldRequest(t, f, heraldCall{"POST", path, `{"action":"stop"}`, keySecret, "http://elsewhere.lan"}); w.Code != 403 || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("unlisted dashboard admitted", w.Code)
	}
	codes := map[int]int{}
	for range 10 {
		codes[heraldRequest(t, f, heraldCall{"POST", path, `{"action":"stop"}`, keySecret, "http://dash.lan"}).Code]++
	}
	if codes[202] == 0 || codes[429] == 0 {
		t.Fatal("button mashing not limited", codes)
	}
}

func TestJukeboxPreflightAndDashboardBoundary(t *testing.T) {
	f, _, _ := keyFixture(t, "admin", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }))
	r := httptest.NewRequestWithContext(t.Context(), "OPTIONS", "http://example.com/api/herald/v1/players/invented/commands", nil)
	r.Header.Set("Origin", "http://dash.lan")
	r.Header.Set("Access-Control-Request-Method", "POST")
	w := httptest.NewRecorder()
	f.srv.Handler.ServeHTTP(w, r)
	if w.Code != 204 || !strings.Contains(w.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Fatal(w.Code, w.Header())
	}
	if w := heraldRequest(t, f, heraldCall{"GET", "/api/herald/v1/jukebox/state", "", keySecret, ""}); w.Code != http.StatusOK {
		t.Fatal("jukebox needs no dashboard sign-in", w.Code)
	}
	for _, path := range []string{"/api/v1/players", "/api/v1/keys", "/api/v1/library"} {
		if w := heraldRequest(t, f, heraldCall{"GET", path, "", keySecret, ""}); w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "api_key_required") {
			t.Fatal("a jukebox secret opened a dashboard route", path, w.Code)
		}
	}
}

func TestJukeboxCoversNeedTheirPassAndOneOfItsCards(t *testing.T) {
	f, store, _ := keyFixture(t, "admin", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }))
	pass, key := store.j.ArtPass(), strings.Repeat("c", 64)
	if w := heraldRequest(t, f, heraldCall{"GET", "/api/herald/v1/art/" + pass + "/" + key, "", "", ""}); w.Code != http.StatusOK {
		t.Fatal("a cover address did not work without the header", w.Code)
	}
	for _, path := range []string{"/api/herald/v1/art/7-" + strings.Repeat("0", 32) + "/" + key, "/api/herald/v1/art/" + pass + "/" + strings.Repeat("d", 64)} {
		if w := heraldRequest(t, f, heraldCall{"GET", path, "", "", ""}); w.Code != http.StatusNotFound {
			t.Fatal("cover served with a wrong pass or for a card outside the jukebox", path, w.Code)
		}
	}
	store.j.SecretHash = strings.Repeat("r", 64)
	if w := heraldRequest(t, f, heraldCall{"GET", "/api/herald/v1/art/" + pass + "/" + key, "", "", ""}); w.Code != http.StatusNotFound {
		t.Fatal("an old pass works after a new key", w.Code)
	}
}

func TestJukeboxPageHasItsOwnFramingAndNoCache(t *testing.T) {
	f, store, _ := keyFixture(t, "admin", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }))
	w := heraldRequest(t, f, heraldCall{"GET", "/jukebox/" + keySecret, "", "", ""})
	csp := w.Header().Get("Content-Security-Policy")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "<title>Jukebox") || !strings.Contains(csp, "frame-ancestors *") ||
		w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("the page needs no sign-in, may be framed and is never kept", w.Code, w.Header())
	}
	if strings.Contains(csp, "https:") {
		t.Fatal("the jukebox page reaches beyond this server", csp)
	}
	store.j.Origins = []string{"http://dash.lan:8123"}
	if csp := heraldRequest(t, f, heraldCall{"GET", "/jukebox/" + keySecret, "", "", ""}).Header().Get("Content-Security-Policy"); !strings.HasSuffix(csp, "frame-ancestors 'self' http://dash.lan:8123") {
		t.Fatal("listed dashboard addresses do not limit framing", csp)
	}
	if w := heraldRequest(t, f, heraldCall{"GET", "/jukebox/" + strings.Repeat("x", apikey.SecretLength), "", "", ""}); w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "<title>Jukebox") {
		t.Fatal("a link that no longer works should still get the page, which says so", w.Code)
	}
	if w := heraldRequest(t, f, heraldCall{"GET", "/jukebox.html", "", "", ""}); w.Code != http.StatusNotFound {
		t.Fatal("the page is served by its file name without its own policy", w.Code)
	}
	if csp := heraldRequest(t, f, heraldCall{"GET", "/", "", "", ""}).Header().Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatal("the dashboard must stay unframeable", csp)
	}
}

func TestJukeboxEventsShowOnlyItsPlayers(t *testing.T) {
	f, _, _ := keyFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }))
	srv := httptest.NewServer(f.srv.Handler)
	defer srv.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/herald/v1/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "example.com"
	req.Header.Set("Authorization", "Bearer "+keySecret)
	response, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != 200 || response.Header.Get("Content-Type") != "text/event-stream" || response.Header.Get("Set-Cookie") != "" {
		t.Fatal(response.StatusCode, response.Header)
	}
	event := readEvent(t, bufio.NewScanner(response.Body))
	var players HeraldPlayersEvent
	if event.kind != "players" || json.Unmarshal([]byte(event.data), &players) != nil {
		t.Fatal("no players event", event)
	}
	if !players.Open || len(players.Players) != 1 || players.Players[0].ID != "invented" || strings.Contains(event.data, "control_revision") {
		t.Fatal("event stream leaked beyond the jukebox", event.data)
	}
}
