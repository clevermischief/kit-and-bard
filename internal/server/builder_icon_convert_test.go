package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/icons"
	"kitandbard/internal/studio"
)

func (f *fakeBuilder) ConvertIcon(_ context.Context, data []byte, fit icons.Fit, frames icons.Frames) (studio.ConvertedIcon, error) {
	switch {
	case string(data) == "busy":
		return studio.ConvertedIcon{}, studio.ErrConvertBusy
	case string(data) == "long":
		return studio.ConvertedIcon{}, studio.ErrIconTooLarge
	case fit.Mode == icons.FitBox && (fit.Square == nil || *fit.Square != icons.Square{X: 4, Y: 2, Size: 30}):
		return studio.ConvertedIcon{}, studio.ErrIconInvalid
	case frames != icons.Frames{From: 2, To: 9, Every: 3}:
		return studio.ConvertedIcon{}, studio.ErrIconInvalid
	}
	return studio.ConvertedIcon{GIF: []byte("GIF89a moving"), Frames: 3, Duration: 1200 * time.Millisecond}, nil
}

func TestBuilderIconConvertRoute(t *testing.T) {
	f := builderFixture(t, &fakeBuilder{})
	body := func(data, fit string, size int) string {
		b, _ := json.Marshal(BuilderIconConvertRequest{Data: base64.StdEncoding.EncodeToString([]byte(data)), Fit: fit, X: 4, Y: 2, Size: size, From: 2, To: 9, Every: 3})
		return string(b)
	}
	w := f.request(t, "POST", "/api/v1/builder/icons/convert", body("GIF89a...", "box", 30))
	h := w.Header()
	if w.Code != 200 || w.Body.String() != "GIF89a moving" || h.Get("Content-Type") != "image/gif" || h.Get("X-Frames") != "3" ||
		h.Get("X-Duration-Ms") != "1200" || h.Get("Cache-Control") != "no-store" || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("convert %d %q %v", w.Code, w.Body, h)
	}
	for in, code := range map[string]int{
		body("GIF89a", "box", 0): 400, `{"data":"not base64!","fit":"contain"}`: 400, body("busy", "contain", 0): 429, body("long", "contain", 0): 422,
	} {
		w := f.request(t, "POST", "/api/v1/builder/icons/convert", in)
		var answer map[string]string
		if w.Code != code || json.Unmarshal(w.Body.Bytes(), &answer) != nil || answer["error"] == "" {
			t.Errorf("%s: %d %s, want %d", in, w.Code, w.Body, code)
		}
	}
}

// TestBodyLimitsFollowTheRoute keeps 64 KiB everywhere but the routes that carry drafts, moving
// icons, drawings or a GIF to convert.
func TestBodyLimitsFollowTheRoute(t *testing.T) {
	for path, want := range map[string]int64{
		"/api/v1/builder/icons/convert": 14 << 20, "/api/v1/builder/icons": 384 << 10, "/api/v1/builder/drawings/7": 384 << 10,
		"/api/v1/builder/drafts/3": 320 << 10, "/api/v1/builder/icons/fetch": 64 << 10, "/api/v1/builder/icons/x/name": 64 << 10, "/api/v1/settings": 64 << 10,
	} {
		if got := bodyLimit(path); got != want {
			t.Errorf("%s: %d, want %d", path, got, want)
		}
	}
	f := builderFixture(t, &fakeBuilder{})
	big := `{"url":"https://example.com/` + strings.Repeat("a", 70<<10) + `"}`
	if w := f.request(t, "POST", "/api/v1/builder/icons/fetch", big); w.Code != 413 {
		t.Fatalf("70 KiB to fetch: %d", w.Code)
	}
}
