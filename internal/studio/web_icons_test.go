package studio

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"log/slog"
	"reflect"
	"testing"
	"time"

	"kitandbard/internal/streams"
)

type fakeWebIcons struct {
	data  []byte
	kind  string
	err   error
	fresh bool
}

func (f *fakeWebIcons) FreshIcon(_ context.Context, owner, _ string, fresh bool) ([]byte, string, error) {
	if owner != "studio" {
		return nil, "", streams.ErrIconUnavailable
	}
	f.fresh = fresh
	return f.data, f.kind, f.err
}

func pngOfSize(t *testing.T, side int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, side, side))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func webIconService(t *testing.T, f *fakeWebIcons) *Service {
	t.Helper()
	s, err := New(Options{Store: newFakeStore(), Yoto: &fakeYoto{}, WebIcons: f, Now: func() time.Time { return time.UnixMilli(5) },
		Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCheckWebIconWarnsWithoutRefusing(t *testing.T) {
	icon16, icon20 := pngOfSize(t, 16), pngOfSize(t, 20)
	for name, tc := range map[string]struct {
		fetch *fakeWebIcons
		want  WebIconCheck
	}{
		"icon":    {&fakeWebIcons{data: icon16, kind: "image/png"}, WebIconCheck{Status: WebIconOK, Format: "image/png", Width: 16, Height: 16, Frames: 1, Preview: icon16}},
		"larger":  {&fakeWebIcons{data: icon20, kind: "image/png"}, WebIconCheck{Status: WebIconOK, Format: "image/png", Width: 20, Height: 20, Frames: 1, Preview: icon20, Warnings: []string{WarnNot16x16}}},
		"jpeg":    {&fakeWebIcons{data: []byte{0xff, 0xd8, 0xff}, kind: "image/jpeg"}, WebIconCheck{Status: WebIconOK, Format: "image/jpeg", Preview: []byte{0xff, 0xd8, 0xff}, Warnings: []string{WarnNotPNGOrGIF}}},
		"page":    {&fakeWebIcons{err: streams.ErrNotImage}, WebIconCheck{Status: WebIconNotImage}},
		"down":    {&fakeWebIcons{err: streams.ErrIconUnavailable}, WebIconCheck{Status: WebIconUnavailable}},
		"too big": {&fakeWebIcons{data: append(pngOfSize(t, 16), make([]byte, maxWebIconPreview)...), kind: "image/png"}, WebIconCheck{Status: WebIconOK, Format: "image/png", Width: 16, Height: 16, Frames: 1}},
	} {
		got, err := webIconService(t, tc.fetch).CheckWebIcon(t.Context(), "http://192.168.1.20/moon.png", true)
		tc.want.HomeNetwork, tc.want.CheckedAt = true, time.UnixMilli(5)
		if tc.want.Warnings == nil {
			tc.want.Warnings = []string{}
		}
		if err != nil || !reflect.DeepEqual(got, tc.want) || !tc.fetch.fresh {
			t.Errorf("%s: %+v %v, want %+v", name, got, err, tc.want)
		}
	}
	if _, err := webIconService(t, &fakeWebIcons{}).CheckWebIcon(t.Context(), "file:///etc/passwd", false); err != ErrInvalid {
		t.Fatal("a non-web address was fetched", err)
	}
}
