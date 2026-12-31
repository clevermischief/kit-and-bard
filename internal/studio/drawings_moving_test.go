package studio

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"kitandbard/internal/icons"
)

func movingIcon(t *testing.T, side int) []byte {
	t.Helper()
	frames := []icons.Frame{{Pix: bytes.Repeat([]byte{200, 0, 0, 255}, side*side), Delay: 10}, {Pix: bytes.Repeat([]byte{0, 0, 200, 255}, side*side), Delay: 10}}
	out, err := icons.EncodeGIF(frames, side)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestMovingDrawingsKeepTheirGIF keeps a moving icon as a drawing; its preview is the
// GIF's first frame, whatever the browser sent.
func TestMovingDrawingsKeepTheirGIF(t *testing.T) {
	now := time.UnixMilli(1800000000000)
	s, store := newSaveService(t, nil, nil, &now)
	gif := movingIcon(t, icons.Side)
	d, err := s.CreateDrawing(t.Context(), Drawing{Name: "Flicker", Kind: DrawingMoving, Doc: DrawingDoc{Side: icons.Side, GIF: gif}})
	if err != nil || store.drawings[d.ID].Kind != DrawingMoving || !bytes.Equal(d.Preview, bytes.Repeat([]byte{200, 0, 0, 255}, 256)) {
		t.Fatalf("created %v %d preview bytes: %v", d.Kind, len(d.Preview), err)
	}
	if still, _ := s.CreateDrawing(t.Context(), testDrawing("plain")); still.Kind != DrawingStill {
		t.Fatalf("a drawing without a kind is still, got %q", still.Kind)
	}
	bad := map[string]Drawing{
		"layers too":  {Kind: DrawingMoving, Doc: DrawingDoc{Side: icons.Side, GIF: gif, Layers: testDrawing("x").Doc.Layers}},
		"not a GIF":   {Kind: DrawingMoving, Doc: DrawingDoc{Side: icons.Side, GIF: []byte("\x89PNG\r\n\x1a\n")}},
		"20×20":       {Kind: DrawingMoving, Doc: DrawingDoc{Side: icons.Side, GIF: movingIcon(t, 20)}},
		"over 256KiB": {Kind: DrawingMoving, Doc: DrawingDoc{Side: icons.Side, GIF: append(gif, make([]byte, icons.MaxGIFBytes)...)}},
		"other kind":  {Kind: "layered", Doc: DrawingDoc{Side: icons.Side, GIF: gif}},
		"still + GIF": func() Drawing { d := testDrawing("x"); d.Doc.GIF = gif; return d }(),
	}
	for name, d := range bad {
		if _, err := s.CreateDrawing(t.Context(), d); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
