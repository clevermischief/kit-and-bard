package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"kitandbard/internal/builder"
	"kitandbard/internal/studio"
)

func TestBuilderCoversListsEveryReadyMadeCoverAsATile(t *testing.T) {
	f := builderFixture(t, &fakeBuilder{})
	w := f.request(t, "GET", "/api/v1/builder/covers", "")
	var list BuilderCoverList
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &list) != nil || len(list.Covers) != 176 {
		t.Fatalf("%d %d", w.Code, len(list.Covers))
	}
	first := list.Covers[0]
	if first.Name != "apple_blue" || first.Picture != "apple" || first.Colour != "blue" ||
		first.Image != "/api/v1/artwork/https://cdn.yoto.io/myo-cover/apple_blue.gif/tile1" {
		t.Fatalf("%+v", first)
	}
}

const coverDigest = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func (f *fakeBuilder) SaveCover(_ context.Context, d studio.CoverDesign, image []byte) (studio.Cover, error) {
	if string(image) == "not a picture" {
		return studio.Cover{}, studio.ErrCoverInvalid
	}
	f.cover = studio.Cover{ID: 7, Design: d, Image: studio.CoverFile{ContentType: "image/jpeg", Data: image}}
	return f.cover, nil
}

func (f *fakeBuilder) Cover(_ context.Context, id int64) (studio.Cover, error) {
	if id != f.cover.ID {
		return studio.Cover{}, studio.ErrNotFound
	}
	return f.cover, nil
}

func (f *fakeBuilder) SaveCoverPicture(_ context.Context, data []byte) (string, error) {
	f.sent = string(data)
	return coverDigest, nil
}

func (f *fakeBuilder) CoverPicture(_ context.Context, digest string) (studio.CoverFile, error) {
	if digest != coverDigest {
		return studio.CoverFile{}, studio.ErrNotFound
	}
	return studio.CoverFile{ContentType: "image/webp", Data: []byte(f.sent)}, nil
}

func (f *fakeBuilder) CoverSeries(context.Context) ([]studio.CoverSeries, error) {
	return []studio.CoverSeries{{Name: "Lantern Tales", Kind: "spine", At: "top-left", Colour: "#102030", Font: "story"}}, f.err
}

func TestBuilderListsSeriesLooks(t *testing.T) {
	f := builderFixture(t, &fakeBuilder{})
	want := `{"series":[{"name":"Lantern Tales","kind":"spine","at":"top-left","colour":"#102030","font":"story"}]}`
	if w := f.request(t, "GET", "/api/v1/builder/cover-series", ""); w.Code != 200 || strings.TrimSpace(w.Body.String()) != want {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestBuilderKeepsACoverPicture(t *testing.T) {
	f := builderFixture(t, &fakeBuilder{})
	encoded := base64.StdEncoding.EncodeToString([]byte("picture bytes"))
	if w := f.request(t, "POST", "/api/v1/builder/cover-pictures", `{"data":"`+encoded+`"}`); w.Code != 201 || !strings.Contains(w.Body.String(), coverDigest) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := f.request(t, "GET", "/api/v1/builder/cover-pictures/"+coverDigest, ""); w.Code != 200 || w.Body.String() != "picture bytes" || w.Header().Get("Content-Type") != "image/webp" {
		t.Fatalf("%d %s", w.Code, w.Body)
	} else if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cover Cache-Control = %q, want no-store", got)
	}
}

func TestBuilderKeepsACover(t *testing.T) {
	f := builderFixture(t, &fakeBuilder{})
	encoded := base64.StdEncoding.EncodeToString([]byte("picture bytes"))
	design := `{"version":1,"background":{"kind":"blend","colour":"#ffffff"},"pictures":[{"picture":"` + coverDigest + `","x":0.5,"y":0.4,"width":1,"turn":-12.5,"flip":true,"crop_x":0.25,"crop_y":0,"crop_width":0.5,"crop_height":1,"shape":"circle"}],` +
		`"texts":[{"text":"Title","x":0.5,"y":0.1,"size":0.1,"font":"round","colour":"#ffffff","effect":"shadow"}],"mark":{"kind":"corner","at":"top-left","name":"Tales","number":"2","colour":"#102030","font":"round"}}`
	var sent BuilderCoverDesign
	if err := json.Unmarshal([]byte(design), &sent); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"POST /api/v1/builder/covers", "GET /api/v1/builder/covers/7"} {
		method, address, _ := strings.Cut(path, " ")
		body, want := "", 200
		if method == "POST" {
			body, want = `{"design":`+design+`,"image":"`+encoded+`"}`, 201
		}
		w := f.request(t, method, address, body)
		var got BuilderKeptCover
		if w.Code != want || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Cover != "kept:7" || got.Image != "/api/v1/builder/covers/7/image" ||
			!reflect.DeepEqual(got.Design, sent) {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
	}
	if w := f.request(t, "GET", "/api/v1/builder/covers/7/image", ""); w.Code != 200 || w.Body.String() != "picture bytes" || w.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("%d %s", w.Code, w.Body)
	} else if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cover Cache-Control = %q, want no-store", got)
	}
}

func TestBuilderCoverRefusals(t *testing.T) {
	f := builderFixture(t, &fakeBuilder{})
	bad := base64.StdEncoding.EncodeToString([]byte("not a picture"))
	for _, c := range []struct {
		method, path, body string
		code               int
		want               string
	}{
		{"POST", "/api/v1/builder/covers", `{"design":{},"image":"%%%"}`, 400, "cover_invalid"},
		{"POST", "/api/v1/builder/covers", `{"design":{},"image":"` + bad + `"}`, 400, "cover_invalid"},
		{"POST", "/api/v1/builder/cover-pictures", `{"data":"%%%"}`, 400, "cover_invalid"},
		{"GET", "/api/v1/builder/covers/9", "", 404, "cover_not_found"},
		{"GET", "/api/v1/builder/covers/9/image", "", 404, "cover_not_found"},
		{"GET", "/api/v1/builder/covers/x", "", 400, "invalid_builder_request"},
		{"GET", "/api/v1/builder/cover-pictures/x", "", 404, "cover_not_found"},
	} {
		if w := f.request(t, c.method, c.path, c.body); w.Code != c.code || !strings.Contains(w.Body.String(), c.want) {
			t.Errorf("%s %s: %d %s", c.method, c.path, w.Code, w.Body)
		}
	}
}

func TestDraftViewShowsItsCover(t *testing.T) {
	source := &fakeBuilder{draft: studio.Draft{ID: 3, Revision: 1, Body: studio.Body{Draft: builder.Draft{Title: "Book", Cover: "kept:7"}, Edit: &studio.Edit{CardID: "cardA", Cover: "kept:5"}}}}
	f := builderFixture(t, source)
	for cover, image := range map[string]string{"kept:7": "/api/v1/builder/covers/7/image", "star_green": "",
		"https://card-content.yotoplay.com/abc": "/api/v1/artwork/https://card-content.yotoplay.com/abc/tile1"} {
		source.draft.Body.Cover = cover
		w := f.request(t, "GET", "/api/v1/builder/drafts/3", "")
		var got BuilderDraftView
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.CoverImage != image || got.CardCover != "kept:5" {
			t.Errorf("%s: %d %q %q", cover, w.Code, got.CoverImage, got.CardCover)
		}
	}
}
