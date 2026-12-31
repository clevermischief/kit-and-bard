package server

import (
	"context"
	"strings"
	"testing"

	"kitandbard/internal/actor"
	"kitandbard/internal/listeners"
)

type fakeListeners struct {
	err   error
	saved listeners.Listener
	card  listeners.ListenerCard
}

func (f *fakeListeners) Overview(context.Context) (listeners.Overview, error) {
	return listeners.Overview{Listeners: []listeners.Listener{{ID: 1, Name: "Ada", Players: []string{"p1"}, Revision: 1}},
		Cards: []listeners.ListenerCard{{CardID: "c1", Listeners: []int64{1}, Stars: 4, Revision: 2}}}, f.err
}

func (f *fakeListeners) Create(_ context.Context, l listeners.Listener) (listeners.Listener, error) {
	l.ID, l.Revision = 3, 1
	f.saved = l
	return l, f.err
}

func (f *fakeListeners) Update(_ context.Context, l listeners.Listener) (listeners.Listener, error) {
	f.saved = l
	l.Revision++
	return l, f.err
}

func (f *fakeListeners) Delete(context.Context, int64) error { return f.err }

func (f *fakeListeners) SaveCard(_ context.Context, c listeners.ListenerCard) (listeners.ListenerCard, error) {
	f.card = c
	c.Revision++
	return c, f.err
}

func listenerFixture(t *testing.T, source ListenerSource) *accountFixture {
	t.Helper()
	f, _ := editedCommandFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }),
		func(o *AccountOptions) { o.Listeners = source })
	return f
}

func TestListenerRoutes(t *testing.T) {
	source := &fakeListeners{}
	f := listenerFixture(t, source)
	if w := f.request(t, "GET", "/api/v1/listeners", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"listeners":[{"id":1,"name":"Ada","colour":"","players":["p1"],"revision":1}]`) ||
		!strings.Contains(w.Body.String(), `"cards":[{"card_id":"c1","listeners":[1],"stars":4,"revision":2}],"max_profiles":12,"max_favourites":500`) {
		t.Fatalf("overview %d %s", w.Code, w.Body)
	}
	if w := f.request(t, "POST", "/api/v1/listeners", `{"name":"Bo","colour":"green","players":["p2"],"revision":0}`); w.Code != 201 || source.saved.Name != "Bo" {
		t.Fatalf("create %d %s", w.Code, w.Body)
	}
	if w := f.request(t, "PUT", "/api/v1/listeners/3", `{"name":"Bo","colour":"","players":[],"revision":1}`); w.Code != 200 || source.saved.ID != 3 || source.saved.Revision != 1 {
		t.Fatalf("update %d %s", w.Code, w.Body)
	}
	if w := f.request(t, "PUT", "/api/v1/listeners/x", `{"name":"Bo","colour":"","players":[],"revision":1}`); w.Code != 404 {
		t.Fatalf("bad id %d", w.Code)
	}
	if w := f.request(t, "PUT", "/api/v1/cards/c1/listeners", `{"listeners":[1],"stars":5,"revision":2}`); w.Code != 200 || source.card.CardID != "c1" || source.card.Stars != 5 {
		t.Fatalf("card %d %s", w.Code, w.Body)
	}
	if w := f.request(t, "DELETE", "/api/v1/listeners/3", ""); w.Code != 204 {
		t.Fatalf("delete %d", w.Code)
	}
	if w := f.request(t, "POST", "/api/v1/listeners", `{"name":"Bo","age":4}`); w.Code != 400 {
		t.Fatalf("unknown field %d", w.Code)
	}
}

func TestListenerErrorsMapToStatusCodes(t *testing.T) {
	source := &fakeListeners{}
	f := listenerFixture(t, source)
	for err, code := range map[error]int{listeners.ErrInvalid: 400, listeners.ErrNotFound: 404, listeners.ErrConflict: 409, listeners.ErrTooMany: 409,
		listeners.ErrFull: 409, listeners.ErrCard: 404} {
		source.err = err
		if w := f.request(t, "PUT", "/api/v1/cards/c1/listeners", `{"listeners":[],"stars":0,"revision":0}`); w.Code != code {
			t.Fatalf("%v: %d", err, w.Code)
		}
	}
}

func TestListenersUnavailableWithoutService(t *testing.T) {
	f := listenerFixture(t, nil)
	if w := f.request(t, "GET", "/api/v1/listeners", ""); w.Code != 503 {
		t.Fatalf("%d", w.Code)
	}
}
