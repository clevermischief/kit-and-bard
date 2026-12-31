package server

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/actor"
	"kitandbard/internal/listeners"
)

type fakeHeard struct {
	from, to time.Time
	entries  []string
	ids      []int64
	err      error
}

func (f *fakeHeard) HeardBetween(_ context.Context, from, to time.Time) ([]listeners.Heard, error) {
	f.from, f.to = from, to
	return []listeners.Heard{{EntryID: "e1", Listeners: []int64{1}}}, f.err
}

func (f *fakeHeard) SaveHeard(_ context.Context, entries []string, ids []int64, _ time.Time) error {
	f.entries, f.ids = entries, ids
	return f.err
}

func TestHeardRoutes(t *testing.T) {
	source := &fakeHeard{}
	f, _ := editedCommandFixture(t, "none", commandFunc(func(context.Context, string, actor.ControlRequest) error { return nil }),
		func(o *AccountOptions) { o.Heard = source })
	if w := f.request(t, "GET", "/api/v1/history/listeners?from=1000&to=2000", ""); w.Code != 200 || w.Body.String() != `{"entries":[{"entry_id":"e1","listeners":[1]}]}`+"\n" || source.to.UnixMilli() != 2000 {
		t.Fatalf("read %d %q", w.Code, w.Body)
	}
	if w := f.request(t, "GET", "/api/v1/history/listeners?from=x", ""); w.Code != 400 {
		t.Fatalf("bad range %d", w.Code)
	}
	if w := f.request(t, "PUT", "/api/v1/history/listeners", `{"entries":["e1","e2"],"listeners":[1]}`); w.Code != 204 || !slices.Equal(source.entries, []string{"e1", "e2"}) {
		t.Fatalf("save %d %s", w.Code, w.Body)
	}
	source.err = listeners.ErrNotFound
	if w := f.request(t, "PUT", "/api/v1/history/listeners", `{"entries":["gone"],"listeners":[]}`); w.Code != 404 || !strings.Contains(w.Body.String(), "history_entry_not_found") {
		t.Fatalf("missing %d %s", w.Code, w.Body)
	}
}
