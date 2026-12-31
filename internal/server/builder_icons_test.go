package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"kitandbard/internal/icons"
	"kitandbard/internal/studio"
)

func (f *fakeBuilder) Icons(context.Context) (studio.IconList, error) {
	return studio.IconList{Icons: f.icons, Read: 1, Total: 3,
		Reads: map[string]time.Time{studio.CatalogYoto: time.UnixMilli(1800000000000)}}, f.err
}

func TestBuilderIconsRoute(t *testing.T) {
	source := &fakeBuilder{icons: []icons.Icon{
		{Ref: "yoto:#moon_icon1", Title: "Moon", Sources: icons.FromCards | icons.FromYoto, Count: 2,
			Uses: []icons.Use{{CardID: "cardA", CardTitle: "Bedtime", Title: "Moonrise"}}, SameAs: []string{"yoto:#moon_upload"},
			Group: 1, Width: 16, Height: 16, Frames: 1},
		{Ref: "yoto:#upload_two", Sources: icons.FromUploads},
	}}
	f := builderFixture(t, source)
	w := f.request(t, "GET", "/api/v1/builder/icons", "")
	var view BuilderIconList
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || len(view.Icons) != 2 {
		t.Fatalf("icons %d %s", w.Code, w.Body)
	}
	checkIconChoices(t, view)
	checkIconsRevalidate(t, f, w.Header().Get("ETag"))
}

// checkIconChoices expects the folded, grouped named icon and a bare upload.
func checkIconChoices(t *testing.T, view BuilderIconList) {
	t.Helper()
	moon := BuilderIconChoice{Ref: "yoto:#moon_icon1", Title: "Moon", Sources: []string{"cards", "yoto"},
		ImageURL: "/api/v1/artwork/https://media-secure-v2.api.yotoplay.com/icons/moon_icon1", Count: 2,
		Uses: []BuilderIconUse{{CardID: "cardA", CardTitle: "Bedtime", Title: "Moonrise"}}, SameAs: []string{"yoto:#moon_upload"},
		Group: 1, Width: 16, Height: 16, Frames: 1}
	upload := BuilderIconChoice{Ref: "yoto:#upload_two", Sources: []string{"uploads"},
		ImageURL: "/api/v1/artwork/https://media-secure-v2.api.yotoplay.com/icons/upload_two", Uses: []BuilderIconUse{}, SameAs: []string{}}
	if !reflect.DeepEqual(view.Icons, []BuilderIconChoice{moon, upload}) {
		t.Fatalf("icons %+v (lists are [] in JSON, never null)", view.Icons)
	}
	if view.YotoReadAt != 1800000000000 || view.UploadsReadAt != 0 || view.ImagesRead != 1 || view.ImagesTotal != 3 || view.IndexedAt != 1800000000000 {
		t.Fatalf("list %+v", view)
	}
}

// checkIconsRevalidate expects the same answer again as 304 when the browser holds it.
func checkIconsRevalidate(t *testing.T, f *accountFixture, etag string) {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), "GET", "http://example.com/api/v1/builder/icons", nil)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set("If-None-Match", etag)
	w := httptest.NewRecorder()
	f.srv.Handler.ServeHTTP(w, r)
	if etag == "" || w.Code != http.StatusNotModified || w.Body.Len() != 0 || w.Header().Get("Cache-Control") != "private, no-cache" {
		t.Fatalf("revalidate %q: %d %q %s", etag, w.Code, w.Header().Get("Cache-Control"), w.Body)
	}
}

func TestBuilderIconsBounded(t *testing.T) {
	source := &fakeBuilder{}
	for i := range maxIconChoices + 10 {
		source.icons = append(source.icons, icons.Icon{Ref: fmt.Sprintf("yoto:#icon%05d", i), Sources: icons.FromYoto})
	}
	w := builderFixture(t, source).request(t, "GET", "/api/v1/builder/icons", "")
	var view BuilderIconList
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || len(view.Icons) != maxIconChoices {
		t.Fatalf("icons %d, %d listed", w.Code, len(view.Icons))
	}
}

func (f *fakeBuilder) CheckWebIcon(_ context.Context, raw string, _ bool) (studio.WebIconCheck, error) {
	if raw == "ftp://x" {
		return studio.WebIconCheck{}, studio.ErrInvalid
	}
	return studio.WebIconCheck{Status: studio.WebIconOK, Format: "image/png", Width: 20, Height: 20, Frames: 1, Preview: []byte{1, 2},
		HomeNetwork: true, Warnings: []string{studio.WarnNot16x16}, CheckedAt: time.UnixMilli(5)}, f.err
}

func TestBuilderWebIconCheckRoute(t *testing.T) {
	f := builderFixture(t, &fakeBuilder{})
	w := f.request(t, "POST", "/api/v1/builder/web-icons/check", `{"url":"http://lab.home/icon.png","fresh":true}`)
	var view BuilderWebIconCheck
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil {
		t.Fatalf("check %d %s", w.Code, w.Body)
	}
	want := BuilderWebIconCheck{Status: "ok", Format: "image/png", Width: 20, Height: 20, Frames: 1, Preview: "data:image/png;base64,AQI=",
		HomeNetwork: true, Warnings: []string{"not_16x16"}, CheckedAt: 5}
	if !reflect.DeepEqual(view, want) || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("check %+v", view)
	}
	if w := f.request(t, "POST", "/api/v1/builder/web-icons/check", `{"url":"ftp://x"}`); w.Code != 400 {
		t.Fatal("invalid address", w.Code)
	}
}
