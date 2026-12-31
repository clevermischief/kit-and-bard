package studio

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"log/slog"
	"testing"
	"time"

	"kitandbard/internal/icons"
)

func twoFrameGIF(t *testing.T) []byte {
	t.Helper()
	g := &gif.GIF{}
	for _, c := range []color.Color{color.NRGBA{255, 0, 0, 255}, color.NRGBA{0, 0, 255, 255}} {
		img := image.NewPaletted(image.Rect(0, 0, 40, 30), color.Palette{c})
		g.Image, g.Delay = append(g.Image, img), append(g.Delay, 25)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestConvertIconAnswersTheMovingIcon(t *testing.T) {
	s, err := New(Options{Store: newFakeStore(), Yoto: &fakeYoto{}, Now: func() time.Time { return time.UnixMilli(5) }, Queue: 20 * time.Millisecond,
		Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.ConvertIcon(t.Context(), twoFrameGIF(t), icons.Fit{Mode: icons.FitBox, Square: &icons.Square{X: 5, Y: 0, Size: 30}}, icons.Frames{})
	if err != nil || got.Frames != 2 || got.Duration != 500*time.Millisecond || !bytes.HasPrefix(got.GIF, []byte("GIF89a")) {
		t.Fatalf("converted %d frames, %v: %v", got.Frames, got.Duration, err)
	}
	for name, in := range map[string]struct {
		data   []byte
		fit    icons.Fit
		frames icons.Frames
	}{
		"not a GIF":   {[]byte("\x89PNG\r\n\x1a\n"), icons.Fit{Mode: icons.FitContain}, icons.Frames{}},
		"unknown fit": {twoFrameGIF(t), icons.Fit{Mode: "zoom"}, icons.Frames{}},
		"no frame 3":  {twoFrameGIF(t), icons.Fit{Mode: icons.FitContain}, icons.Frames{From: 3}},
	} {
		if _, err := s.ConvertIcon(t.Context(), in.data, in.fit, in.frames); !errors.Is(err, ErrIconInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	huge := []byte("GIF89a\x60\xea\x10\x00\x00\x00\x00")
	if _, err := s.ConvertIcon(t.Context(), huge, icons.Fit{Mode: icons.FitContain}, icons.Frames{}); !errors.Is(err, ErrPictureTooLarge) {
		t.Fatal("huge screen:", err)
	}
	for range convertSlots {
		s.converting <- struct{}{}
	}
	if _, err := s.ConvertIcon(t.Context(), twoFrameGIF(t), icons.Fit{Mode: icons.FitContain}, icons.Frames{}); !errors.Is(err, ErrConvertBusy) {
		t.Fatal("all slots busy:", err)
	}
}
