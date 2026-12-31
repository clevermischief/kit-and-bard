package server

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"kitandbard/internal/actor"
	"kitandbard/internal/auth"
	"kitandbard/internal/modules"
	"kitandbard/internal/services"
)

const (
	fakeServiceKey    = "kb-private-service-key"
	fakeServiceBase   = "http://192.168.1.10:7461/private-base"
	fakeStreamAddress = "https://audio.example/s/k3P9xQ2a"
)

// servicesFake stands where the connected services do. It keeps what it was asked.
type servicesFake struct {
	connections []services.Connection
	input       services.Input
	filter      services.ItemFilter
	request     services.StreamRequest
	fail        error
}

func (f *servicesFake) Connections(context.Context) ([]services.Connection, error) {
	return f.connections, f.fail
}

func (f *servicesFake) Connect(_ context.Context, in services.Input) (services.Connection, error) {
	f.input = in
	if f.fail != nil {
		return services.Connection{}, f.fail
	}
	c := services.Connection{ID: 1, Name: "Household audio", Host: "192.168.1.10:7461", Features: []string{"covers"}, HasKey: true, LastStatus: services.StatusOK, LastAt: 5, LastOKAt: 5}
	f.connections = append(f.connections, c)
	return c, nil
}

func (f *servicesFake) Check(_ context.Context, id int64) (services.Connection, error) {
	if id != 1 || len(f.connections) == 0 {
		return services.Connection{}, services.ErrNotFound
	}
	c := f.connections[0]
	c.LastStatus, c.LastAt = services.FailKey, 9
	return c, nil
}

func (f *servicesFake) Remove(_ context.Context, id int64) error {
	if id != 1 {
		return services.ErrNotFound
	}
	f.connections = nil
	return nil
}

func (f *servicesFake) Sources(context.Context, int64) ([]services.Source, error) {
	return []services.Source{{ID: "shelf", Name: "Home bookshelf", Kinds: []string{"audiobook"}, Icon: true}, {ID: "tunes", Name: "Tunes", Kinds: []string{"music"}}}, f.fail
}

func (f *servicesFake) Items(_ context.Context, _ int64, filter services.ItemFilter) (services.ItemList, error) {
	f.filter = filter
	return services.ItemList{Truncated: true, Items: []services.Item{
		{ID: "item-17", Source: "shelf", Kind: "audiobook", Title: "The Lantern Boat", Authors: []string{"Alex Reed"}, Narrators: []string{}, AddedAt: 1793644200000, Series: "The River Books #2", Seconds: 17464, Available: true, Cover: true,
			Listeners: []services.Listener{{ID: "listener-1", Label: "Sam"}, {ID: "listener-2", Label: "Alex"}}, Layouts: []string{"single"}, PartsCount: 21},
		{ID: "item-19", Source: "tunes", Kind: "audiobook", Title: "The Returned Loan", Authors: []string{}, Narrators: []string{}, Reason: "It is not on loan now.", Layouts: []string{"single"}},
	}}, f.fail
}

func (f *servicesFake) Item(_ context.Context, _ int64, item string) (services.Item, error) {
	if item != "item-17" {
		return services.Item{}, services.Failure{Code: services.FailNotFound}
	}
	return services.Item{ID: "item-17", Title: "The Lantern Boat", Available: true, Layouts: []string{"single"}, Description: "A boat.",
		Parts: []services.Part{{Number: 1, Title: "Opening Credits", Seconds: 42}}}, nil
}

func (f *servicesFake) Streams(_ context.Context, _ int64, _ string, req services.StreamRequest) (services.Streams, error) {
	f.request = req
	return services.Streams{{Title: "The Lantern Boat", URL: fakeStreamAddress, Format: "mp3"}}, f.fail
}

func (f *servicesFake) Cover(_ context.Context, _ int64, item string) (services.Image, error) {
	if item != "item-17" {
		return services.Image{}, services.Failure{Code: services.FailNotFound}
	}
	return services.Image{ContentType: "image/png", Data: []byte("\x89PNG picture")}, nil
}

func (f *servicesFake) SourceIcon(context.Context, int64, string) (services.Image, error) {
	return services.Image{ContentType: "image/webp", Data: []byte("RIFF icon")}, f.fail
}

func servicesFixture(t *testing.T, mode string, enabled modules.Selection) (*accountFixture, *servicesFake) {
	t.Helper()
	fake := &servicesFake{}
	f, _ := editedCommandFixture(t, mode, commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }),
		func(o *AccountOptions) {
			o.Modules, o.Services, o.StudioVault, o.Artwork = enabled, fake, o.Vault, fakeArtwork{}
		})
	return f, fake
}

// Every route a parent or the builder uses, with a body for the ones that change something.
var serviceRoutes = []struct{ method, path, body string }{
	{"GET", "/api/v1/services", ""},
	{"POST", "/api/v1/services", `{"address":"` + fakeServiceBase + `","key":"` + fakeServiceKey + `","name":""}`},
	{"POST", "/api/v1/services/1/check", `{}`},
	{"GET", "/api/v1/services/1/sources", ""},
	{"GET", "/api/v1/services/1/sources/shelf/icon", ""},
	{"GET", "/api/v1/services/1/items", ""},
	{"GET", "/api/v1/services/1/items/item-17", ""},
	{"GET", "/api/v1/services/1/items/item-17/cover", ""},
	{"POST", "/api/v1/services/1/items/item-17/streams", `{"listener":"listener-1","layout":"single"}`},
	{"DELETE", "/api/v1/services/1", `{}`},
}

// answered sends one request as Kit & Bard's own page does and decodes a 2xx answer.
func answered[T any](t *testing.T, f *accountFixture, method, path, body string) T {
	t.Helper()
	var out T
	w := f.request(t, method, path, body)
	if w.Code < 200 || w.Code > 299 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
		t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
	}
	return out
}

func sameAnswer(t *testing.T, name string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s:\n got %+v\nwant %+v", name, got, want)
	}
}

func TestServiceRoutesNeedTheAdministrator(t *testing.T) {
	f, fake := servicesFixture(t, "admin", modules.Both)
	for _, route := range serviceRoutes {
		if w := f.request(t, route.method, route.path, route.body); w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), "sign_in_required") {
			t.Fatalf("%s %s without a session: %d %s", route.method, route.path, w.Code, w.Body)
		}
	}
	if fake.input.Key != "" || len(fake.connections) != 0 {
		t.Fatal("a request without a session reached the services")
	}
	body, _ := json.Marshal(auth.Attempt{Name: "parent", Password: "a long passphrase", SetupCode: f.code})
	session := cookieFrom(t, f.request(t, "POST", "/api/v1/auth/claim", string(body)), "kb-session")
	for _, route := range serviceRoutes {
		if w := f.request(t, route.method, route.path, route.body, session); w.Code < 200 || w.Code > 299 {
			t.Fatalf("%s %s as the administrator: %d %s", route.method, route.path, w.Code, w.Body)
		}
	}
}

// Another site's page, a script without the browser's marks and a form are all turned away,
// whoever is signed in.
func TestServiceRoutesAnswerOnlyKitAndBardsOwnPages(t *testing.T) {
	f, fake := servicesFixture(t, "none", modules.Studio)
	strangers := map[string]func(*http.Request){
		"another site":   func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") },
		"a script":       func(r *http.Request) { r.Header.Del("Sec-Fetch-Site") },
		"another origin": func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") },
		"a form":         func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") },
	}
	for _, route := range serviceRoutes {
		for name, edit := range strangers {
			if route.method == "GET" && (name == "another origin" || name == "a form") {
				continue // a read is judged by where it comes from, which the first two cover
			}
			r := httptest.NewRequestWithContext(t.Context(), route.method, "http://example.com"+route.path, strings.NewReader(route.body))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Origin", "http://example.com")
			r.Header.Set("Sec-Fetch-Site", "same-origin")
			edit(r)
			w := httptest.NewRecorder()
			f.srv.Handler.ServeHTTP(w, r)
			if w.Code != http.StatusForbidden && w.Code != http.StatusUnsupportedMediaType {
				t.Fatalf("%s %s from %s: %d %s", route.method, route.path, name, w.Code, w.Body)
			}
		}
	}
	if fake.input.Key != "" || fake.request != (services.StreamRequest{}) {
		t.Fatal("a stranger's request reached the services")
	}
}

func TestServiceRoutesExistOnlyWithStudio(t *testing.T) {
	f, _ := servicesFixture(t, "none", modules.Players)
	for _, route := range serviceRoutes {
		if w := f.request(t, route.method, route.path, route.body); w.Code != http.StatusNotFound {
			t.Fatalf("%s %s without Studio: %d", route.method, route.path, w.Code)
		}
	}
	f, _ = editedCommandFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }),
		func(o *AccountOptions) { o.Modules, o.StudioVault, o.Artwork = modules.Studio, o.Vault, fakeArtwork{} })
	for _, route := range serviceRoutes {
		if w := f.request(t, route.method, route.path, route.body); w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "services_unavailable") {
			t.Fatalf("%s %s with nothing wired: %d %s", route.method, route.path, w.Code, w.Body)
		}
	}
}

func TestServiceAnswersNeverCarryTheKeyOrTheAddress(t *testing.T) {
	f, fake := servicesFixture(t, "none", modules.Studio)
	var all bytes.Buffer
	for _, route := range serviceRoutes[:8] { // all but the one answer that carries a stream's address, and the removal
		w := f.request(t, route.method, route.path, route.body)
		if w.Code < 200 || w.Code > 299 {
			t.Fatalf("%s %s: %d %s", route.method, route.path, w.Code, w.Body)
		}
		all.WriteString(route.path + " " + w.Body.String() + "\n")
	}
	sameAnswer(t, "what reached the service", fake.input, services.Input{Address: fakeServiceBase, Key: fakeServiceKey})
	for _, private := range []string{fakeServiceKey, "private-base", fakeStreamAddress, `"key"`, `"address"`} {
		if strings.Contains(all.String(), private) {
			t.Fatalf("%q is in an answer:\n%s", private, all.String())
		}
	}
	connection := ServiceConnection{ID: 1, Name: "Household audio", Host: "192.168.1.10:7461", Features: []string{"covers"}, HasKey: true, LastStatus: "ok", LastAt: 5, LastOKAt: 5}
	sameAnswer(t, "list", answered[ServiceList](t, f, "GET", "/api/v1/services", ""), ServiceList{Services: []ServiceConnection{connection}, Max: services.MaxConnections})
	connection.LastStatus, connection.LastAt = "key_refused", 9
	sameAnswer(t, "check", answered[ServiceConnection](t, f, "POST", "/api/v1/services/1/check", `{}`), connection)
	if w := f.request(t, "DELETE", "/api/v1/services/1", `{}`); w.Code != http.StatusNoContent || len(fake.connections) != 0 {
		t.Fatal(w.Code)
	}
}

func TestServiceBrowsingForTheBuilder(t *testing.T) {
	f, fake := servicesFixture(t, "none", modules.Studio)
	sameAnswer(t, "sources", answered[ServiceSources](t, f, "GET", "/api/v1/services/7/sources", ""), ServiceSources{Sources: []ServiceSource{
		{ID: "shelf", Name: "Home bookshelf", Kinds: []string{"audiobook"}, IconURL: "/api/v1/services/7/sources/shelf/icon"}, {ID: "tunes", Name: "Tunes", Kinds: []string{"music"}}}})
	lantern := ServiceItem{ID: "item-17", Source: "shelf", Kind: "audiobook", Title: "The Lantern Boat", Authors: []string{"Alex Reed"}, Narrators: []string{}, AddedAt: 1793644200000, Series: "The River Books #2", Seconds: 17464, Available: true,
		CoverURL: "/api/v1/services/7/items/item-17/cover", Listeners: []ServiceListener{{ID: "listener-1", Label: "Sam"}, {ID: "listener-2", Label: "Alex"}}, Layouts: []string{"single"}, Parts: 21}
	loan := ServiceItem{ID: "item-19", Source: "tunes", Kind: "audiobook", Title: "The Returned Loan", Authors: []string{}, Narrators: []string{}, Reason: "It is not on loan now.",
		Listeners: []ServiceListener{}, Layouts: []string{"single"}}
	sameAnswer(t, "items", answered[ServiceItems](t, f, "GET", "/api/v1/services/7/items?source=shelf&kind=audiobook", ""),
		ServiceItems{Items: []ServiceItem{lantern, loan}, Truncated: true, Max: services.MaxItems})
	sameAnswer(t, "filter", fake.filter, services.ItemFilter{Source: "shelf", Kind: "audiobook"})
	detail := answered[ServiceItemDetail](t, f, "GET", "/api/v1/services/7/items/item-17", "")
	sameAnswer(t, "item", []any{detail.Description, detail.Parts, detail.Item.ID}, []any{"A boat.", []ServiceItemPart{{Number: 1, Title: "Opening Credits", Seconds: 42}}, "item-17"})
}

func TestServicePicturesAreAnsweredAsPicturesOnly(t *testing.T) {
	f, _ := servicesFixture(t, "none", modules.Studio)
	for path, want := range map[string][2]string{
		"/api/v1/services/7/items/item-17/cover":   {"image/png", "\x89PNG picture"},
		"/api/v1/services/7/sources/shelf/icon":    {"image/webp", "RIFF icon"},
		"/api/v1/services/7/items/item-99/cover":   {"application/json", `{"error":"service_not_found"}` + "\n"},
		"/api/v1/services/zero/sources/shelf/icon": {"application/json", `{"error":"service_connection_not_found"}` + "\n"},
	} {
		w := f.request(t, "GET", path, "")
		sameAnswer(t, path, [2]string{w.Header().Get("Content-Type"), w.Body.String()}, want)
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(path, "may be kept by the browser")
		}
		if w.Code == 200 && (w.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.HasPrefix(w.Header().Get("Content-Security-Policy"), "sandbox")) {
			t.Fatal(path, w.Header())
		}
	}
}

// The address goes to the browser in this answer and no other, and never into a log.
func TestServiceStreamsForTheBuilder(t *testing.T) {
	f, fake := servicesFixture(t, "none", modules.Studio)
	want := ServiceStreams{Streams: []ServiceStream{{Title: "The Lantern Boat", URL: fakeStreamAddress, Format: "mp3"}}}
	w := f.request(t, "POST", "/api/v1/services/7/items/item-17/streams", `{"listener":"","layout":""}`)
	var streams ServiceStreams
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &streams) != nil || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(w.Code, w.Body.String())
	}
	sameAnswer(t, "streams", streams, want)
	sameAnswer(t, "no listener is sent on", fake.request, services.StreamRequest{})
	sameAnswer(t, "streams for one listener", answered[ServiceStreams](t, f, "POST", "/api/v1/services/7/items/item-17/streams", `{"listener":"listener-2","layout":"single"}`), want)
	sameAnswer(t, "the listener is sent on", fake.request, services.StreamRequest{Listener: "listener-2", Layout: "single"})
	var logged bytes.Buffer
	slog.New(slog.NewJSONHandler(&logged, nil)).Info("x", "one", streams.Streams[0], "all", streams)
	if strings.Contains(logged.String(), "audio.example") {
		t.Fatal("a stream address would print into a log:", logged.String())
	}
}

func TestServiceFailuresBecomeShortCodes(t *testing.T) {
	f, fake := servicesFixture(t, "none", modules.Studio)
	for _, test := range []struct {
		fail   error
		status int
		code   string
	}{
		{services.Failure{Code: services.FailKey}, http.StatusBadGateway, "service_key_refused"},
		{services.Failure{Code: services.FailUnreachable}, http.StatusBadGateway, "service_unreachable"},
		{services.Failure{Code: services.FailListener}, http.StatusBadGateway, "service_listener_unavailable"},
		{services.Failure{Code: services.FailNotFound}, http.StatusNotFound, "service_not_found"},
		{services.ErrInvalid, http.StatusBadRequest, "invalid_service"},
		{services.ErrNotFound, http.StatusNotFound, "service_connection_not_found"},
		{services.ErrTooMany, http.StatusConflict, "too_many_services"},
		{context.DeadlineExceeded, http.StatusServiceUnavailable, "services_unavailable"},
	} {
		fake.fail = test.fail
		for _, route := range []struct{ method, path, body string }{serviceRoutes[1], serviceRoutes[3], serviceRoutes[5], serviceRoutes[8]} {
			w := f.request(t, route.method, route.path, route.body)
			wantBody := `{"error":"` + test.code + `"}`
			if test.status >= http.StatusInternalServerError {
				wantBody = `{"error":"` + test.code + `","request_id":"` + w.Header().Get("X-Request-ID") + `"}`
			}
			if w.Code != test.status || strings.TrimSpace(w.Body.String()) != wantBody {
				t.Fatalf("%v on %s: %d %s", test.fail, route.path, w.Code, w.Body)
			}
		}
	}
}

func TestServiceRoutesRefuseWhatTheyDoNotTake(t *testing.T) {
	f, _ := servicesFixture(t, "none", modules.Studio)
	for _, route := range []struct {
		method, path, body string
		status             int
	}{
		{"POST", "/api/v1/services/zero/check", `{}`, 404}, {"DELETE", "/api/v1/services/0", `{}`, 404}, {"DELETE", "/api/v1/services/2", `{}`, 404},
		{"POST", "/api/v1/services", `{"address":"http://a","key":"k","name":"","extra":1}`, 400},
		{"POST", "/api/v1/services/1/items/item-17/streams", `{"listener":"l","layout":"single","url":"http://x"}`, 400}, {"POST", "/api/v1/services/1/check", `not json`, 400},
		{"POST", "/api/v1/services", `{"address":"` + strings.Repeat("a", 70<<10) + `","key":"k","name":""}`, 413},
	} {
		if w := f.request(t, route.method, route.path, route.body); w.Code != route.status {
			t.Fatalf("%s %s: %d %s", route.method, route.path, w.Code, w.Body)
		}
	}
}
