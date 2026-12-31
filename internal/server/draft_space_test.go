package server

import (
	"errors"
	"strings"
	"testing"

	"kitandbard/internal/studio"
)

func TestDraftStorageResponse(t *testing.T) {
	source := &fakeBuilder{err: errors.Join(studio.ErrDraftFull, errors.New("private detail"))}
	f := builderFixture(t, source)
	for _, r := range []struct{ method, path, body string }{
		{"POST", "/api/v1/builder/drafts", `{"draft":{"title":"First","items":[]}}`},
		{"PUT", "/api/v1/builder/drafts/3", `{"revision":1,"draft":{"title":"Second","items":[]}}`},
	} {
		w := f.request(t, r.method, r.path, r.body)
		if w.Code != 507 || !strings.Contains(w.Body.String(), "draft_storage_full") || strings.Contains(w.Body.String(), "private detail") {
			t.Errorf("%s unexpected %d %s", r.method, w.Code, w.Body)
		}
	}
	source.err = errors.New("unrelated failure")
	w := f.request(t, "POST", "/api/v1/builder/drafts", `{"draft":{"title":"Other","items":[]}}`)
	if w.Code != 503 || !strings.Contains(w.Body.String(), "builder_unavailable") {
		t.Fatalf("unrelated failure %d %s", w.Code, w.Body)
	}
}
