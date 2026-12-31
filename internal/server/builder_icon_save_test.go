package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"reflect"
	"testing"

	"kitandbard/internal/icons"
	"kitandbard/internal/studio"
	"kitandbard/internal/yoto"
)

func (f *fakeBuilder) SaveIcon(_ context.Context, in studio.NewIcon) (studio.SavedIcon, error) {
	switch {
	case in.Format != studio.IconRGBA:
		return studio.SavedIcon{}, studio.ErrIconInvalid
	case string(in.Data) == "refused":
		return studio.SavedIcon{}, &yoto.APIError{Method: "POST", Path: "/media/displayIcons/user/me/upload", Status: 400}
	case string(in.Data) == "signed out":
		return studio.SavedIcon{}, &yoto.APIError{Method: "POST", Path: "/media/displayIcons/user/me/upload", Status: 401}
	}
	return studio.SavedIcon{MediaID: "new_icon_" + in.Name, Reused: in.Name == "again",
		Pixels: icons.Pixels{Width: 16, Height: 16, Frames: 1}}, f.err
}

func (f *fakeBuilder) NameIcon(_ context.Context, mediaID, _ string) error {
	if mediaID != "mine" {
		return studio.ErrIconNotFound
	}
	return f.err
}

func TestBuilderIconSaveRoute(t *testing.T) {
	f := builderFixture(t, &fakeBuilder{})
	body := func(format, data, name string) string {
		b, _ := json.Marshal(map[string]string{"format": format, "data": base64.StdEncoding.EncodeToString([]byte(data)), "name": name})
		return string(b)
	}
	w := f.request(t, "POST", "/api/v1/builder/icons", body("rgba", "pixels", "again"))
	var saved BuilderSavedIcon
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &saved) != nil {
		t.Fatalf("save %d %s", w.Code, w.Body)
	}
	want := BuilderSavedIcon{Ref: "yoto:#new_icon_again", MediaID: "new_icon_again", Reused: true, Width: 16, Height: 16, Frames: 1,
		ImageURL: "/api/v1/artwork/https://media-secure-v2.api.yotoplay.com/icons/new_icon_again"}
	if !reflect.DeepEqual(saved, want) {
		t.Fatalf("saved %+v", saved)
	}
	for in, code := range map[string]int{
		body("png", "x", ""): 400, body("rgba", "refused", ""): 502, body("rgba", "signed out", ""): 409, `{"format":"rgba","data":"not base64!"}`: 400,
	} {
		if w := f.request(t, "POST", "/api/v1/builder/icons", in); w.Code != code {
			t.Errorf("%s: %d %s, want %d", in, w.Code, w.Body, code)
		}
	}
}

func TestBuilderIconNameRoute(t *testing.T) {
	f := builderFixture(t, &fakeBuilder{})
	if w := f.request(t, "PUT", "/api/v1/builder/icons/mine/name", `{"name":"Moon"}`); w.Code != 204 {
		t.Fatalf("name %d %s", w.Code, w.Body)
	}
	if w := f.request(t, "PUT", "/api/v1/builder/icons/other/name", `{"name":"Moon"}`); w.Code != 404 || !json.Valid(w.Body.Bytes()) {
		t.Fatalf("unknown %d %s", w.Code, w.Body)
	}
}

func (f *fakeBuilder) FetchPicture(_ context.Context, raw string) ([]byte, string, error) {
	switch raw {
	case "https://example.com/cat.webp":
		return []byte("RIFF....WEBP"), "image/webp", nil
	case "https://example.com/page":
		return nil, "", studio.ErrPictureNotImage
	case "https://example.com/huge.png":
		return nil, "", studio.ErrPictureTooLarge
	case "nonsense":
		return nil, "", studio.ErrInvalid
	}
	return nil, "", studio.ErrPictureUnavailable
}

func TestBuilderPictureFetchRoute(t *testing.T) {
	f := builderFixture(t, &fakeBuilder{})
	w := f.request(t, "POST", "/api/v1/builder/icons/fetch", `{"url":"https://example.com/cat.webp"}`)
	h := w.Header()
	if w.Code != 200 || w.Body.String() != "RIFF....WEBP" || h.Get("Content-Type") != "image/webp" || h.Get("Cache-Control") != "no-store" ||
		h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Content-Disposition") != "attachment" {
		t.Fatalf("picture %d %q %v", w.Code, w.Body, h)
	}
	for raw, code := range map[string]int{"https://example.com/page": 422, "https://example.com/huge.png": 422, "https://example.com/gone.png": 502, "nonsense": 400} {
		w := f.request(t, "POST", "/api/v1/builder/icons/fetch", `{"url":"`+raw+`"}`)
		var body map[string]string
		if w.Code != code || json.Unmarshal(w.Body.Bytes(), &body) != nil || body["error"] == "" {
			t.Errorf("%s: %d %s, want %d", raw, w.Code, w.Body, code)
		}
	}
}
