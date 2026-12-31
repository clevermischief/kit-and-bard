package server

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/library"
	"kitandbard/internal/yoto"
)

func (f *testLibrary) Annotations(context.Context) (library.Annotations, error) {
	return library.Annotations{Cards: []library.AnnotationSummary{{Revision: f.annotation.Revision, Visibility: f.annotation.Visibility, CardID: "A", Pinned: f.annotation.Pinned, HasNotes: f.annotation.Notes != ""}}}, nil
}
func (f *testLibrary) Annotation(_ context.Context, id string) (library.Annotation, error) {
	if id != "A" {
		return library.Annotation{}, library.ErrCardMissing
	}
	result := f.annotation
	result.CardID = "A"
	if result.Visibility == "" {
		result.Visibility = "library"
	}
	return result, nil
}
func (f *testLibrary) SaveAnnotation(ctx context.Context, a library.Annotation) (library.Annotation, error) {
	f.annotationSaves++
	old, err := f.Annotation(ctx, a.CardID)
	if err != nil {
		return old, err
	}
	if old.Revision != a.Revision {
		return old, library.ErrAnnotationConflict
	}
	a.Revision++
	f.annotation = a
	return a, nil
}
func linkAnnotationAccount(t *testing.T, f *accountFixture) {
	t.Helper()
	if err := f.vault.Put(t.Context(), time.Unix(1800000000, 0), yoto.Token{AccessToken: "fake-access", RefreshToken: "fake-refresh", Expiry: time.Unix(1800003600, 0)}); err != nil {
		t.Fatal(err)
	}
}
func TestAnnotationRoutesRequireAccountAndReturnCommittedVersion(t *testing.T) {
	f, source := libraryFixture(t, "none")
	source.annotation = library.Annotation{Visibility: "library", CardID: "A", Notes: "private household note"}
	assertUnlinkedAnnotationsHidden(t, f)
	linkAnnotationAccount(t, f)
	w := f.request(t, "GET", "/api/v1/library/annotations", "")
	if w.Code != 200 || strings.Contains(w.Body.String(), "private household note") {
		t.Fatal("summary exposed note bodies")
	}
	w = f.request(t, "PUT", "/api/v1/cards/A/annotation", `{"visibility":"archived","pinned":true,"notes":"Updated\n<script>literal</script>","revision":0}`)
	var saved library.Annotation
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &saved) != nil || saved.Visibility != "archived" || saved.Revision != 1 || !saved.Pinned || source.annotationSaves != 1 {
		t.Fatal("annotation not saved", w.Code)
	}
	w = f.request(t, "PUT", "/api/v1/cards/A/annotation", `{"visibility":"library","pinned":false,"notes":"Stale","revision":0}`)
	if w.Code != 409 || source.annotation.Notes == "Stale" {
		t.Fatal("stale annotation overwrote")
	}
	w = f.request(t, "GET", "/api/v1/cards/A/annotation", "")
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Body.String(), "Updated") {
		t.Fatal("saved annotation not readable")
	}
	if w := f.request(t, "GET", "/api/v1/cards/Missing/annotation", ""); w.Code != 404 {
		t.Fatal("nonmember annotation available")
	}
}
func TestAnnotationWritesRejectMalformedBodiesAndCrossOriginRequests(t *testing.T) {
	f, source := libraryFixture(t, "none")
	linkAnnotationAccount(t, f)
	for _, body := range []string{`{"pinned":true,"notes":"","revision":0}`, `{"visibility":"wrong","pinned":true,"notes":"","revision":0}`, `{}`, `{"visibility":"library","pinned":true,"revision":0}`, `{"visibility":"library","pinned":null,"notes":"","revision":0}`, `{"visibility":"library","pinned":false,"notes":"","revision":-1}`, `{"visibility":"library","pinned":false,"notes":"","revision":0,"extra":1}`, `{"visibility":"library","pinned":false,"notes":"bad\u0000","revision":0}`} {
		if w := f.request(t, "PUT", "/api/v1/cards/A/annotation", body); w.Code != 400 {
			t.Fatal("invalid annotation accepted", w.Code)
		}
	}
	for _, headers := range []map[string]string{{"Origin": "https://evil.test", "Content-Type": "application/json"}, {"Origin": "http://example.com", "Content-Type": "text/plain"}, {"Origin": "http://example.com", "Content-Type": "application/json", "Sec-Fetch-Site": "cross-site"}} {
		r := httptest.NewRequestWithContext(t.Context(), "PUT", "http://example.com/api/v1/cards/A/annotation", strings.NewReader(`{"visibility":"library","pinned":true,"notes":"","revision":0}`))
		for key, value := range headers {
			r.Header.Set(key, value)
		}
		w := httptest.NewRecorder()
		f.srv.Handler.ServeHTTP(w, r)
		if w.Code != 403 && w.Code != 415 {
			t.Fatal("cross-origin annotation write accepted", w.Code)
		}
	}
	if source.annotationSaves != 0 {
		t.Fatal("invalid write reached storage")
	}
	f, _ = libraryFixture(t, "admin")
	for _, path := range []string{"/api/v1/library/annotations", "/api/v1/cards/A/annotation"} {
		if w := f.request(t, "GET", path, ""); w.Code != 401 {
			t.Fatal("notes bypassed administrator gate")
		}
	}
}

func assertUnlinkedAnnotationsHidden(t *testing.T, f *accountFixture) {
	t.Helper()
	for _, path := range []string{"/api/v1/library/annotations", "/api/v1/cards/A/annotation"} {
		w := f.request(t, "GET", path, "")
		if strings.Contains(w.Body.String(), "private household note") {
			t.Fatal("unlinked notes exposed")
		}
	}
}

func (f *testLibrary) SaveVisibility(ctx context.Context, change library.VisibilityChange) (library.Annotations, error) {
	if len(change.Cards) != 1 {
		return library.Annotations{}, library.ErrAnnotationInvalid
	}
	card := change.Cards[0]
	old, err := f.Annotation(ctx, card.CardID)
	if err != nil {
		return library.Annotations{}, err
	}
	old.Visibility = change.Visibility
	old.Revision = card.Revision
	saved, err := f.SaveAnnotation(ctx, old)
	if err != nil {
		return library.Annotations{}, err
	}
	return library.Annotations{Cards: []library.AnnotationSummary{{CardID: saved.CardID, Visibility: saved.Visibility, Pinned: saved.Pinned, HasNotes: saved.Notes != "", Revision: saved.Revision}}}, nil
}
func TestBulkVisibilityRouteRequiresAccountAndRejectsStaleRequests(t *testing.T) {
	f, source := libraryFixture(t, "none")
	body := `{"visibility":"archived","cards":[{"card_id":"A","revision":0}]}`
	f.request(t, "PUT", "/api/v1/library/visibility", body)
	if source.annotationSaves != 0 {
		t.Fatal("unlinked bulk write reached storage")
	}
	linkAnnotationAccount(t, f)
	w := f.request(t, "PUT", "/api/v1/library/visibility", body)
	if w.Code != 200 || source.annotation.Visibility != "archived" || source.annotationSaves != 1 {
		t.Fatal("batch failed", w.Code)
	}
	if w := f.request(t, "PUT", "/api/v1/library/visibility", body); w.Code != 409 {
		t.Fatal("stale batch accepted", w.Code)
	}
	for _, body := range []string{`{}`, `{"visibility":"hidden","cards":[{"card_id":"A"}]}`, `{"visibility":"library","cards":[{"card_id":"A"},{"card_id":"A"}]}`} {
		if w := f.request(t, "PUT", "/api/v1/library/visibility", body); w.Code != 400 {
			t.Fatal("invalid batch accepted", w.Code)
		}
	}
	f, _ = libraryFixture(t, "admin")
	if w := f.request(t, "PUT", "/api/v1/library/visibility", body); w.Code != 401 {
		t.Fatal("bulk write bypassed administrator")
	}
}
