package icons

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/gif"
	"os"
	"testing"
)

// The Pixel Lab browser smoke's moving GIF and the icon ConvertGIF makes from it, kept in
// testdata. KB_UPDATE_FIXTURES=1 writes them; otherwise this checks the conversion still
// gives exactly that icon.
const (
	smokeSource = "testdata/smoke-moving-48x32.gif"
	smokeIcon   = "testdata/smoke-moving-icon.gif"
)

func smokeGIF(t *testing.T) []byte {
	t.Helper()
	g := &gif.GIF{}
	for _, c := range []color.Color{color.NRGBA{214, 66, 50, 255}, color.NRGBA{37, 99, 235, 255}, color.NRGBA{46, 160, 67, 255},
		color.NRGBA{214, 66, 50, 255}, color.NRGBA{37, 99, 235, 255}, color.NRGBA{46, 160, 67, 255}} {
		img := image.NewPaletted(image.Rect(0, 0, 48, 32), color.Palette{color.Transparent, c})
		for i := range img.Pix {
			img.Pix[i] = 1
		}
		g.Image, g.Delay = append(g.Image, img), append(g.Delay, 10)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestSmokeFixtures(t *testing.T) {
	source := smokeGIF(t)
	icon, err := ConvertGIF(context.Background(), source, Fit{Mode: FitBox, Square: &Square{X: 8, Y: 0, Size: 32}}, Frames{}, Side)
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("KB_UPDATE_FIXTURES") == "1" {
		for path, data := range map[string][]byte{smokeSource: source, smokeIcon: icon} {
			if err := os.WriteFile(path, data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	for path, want := range map[string][]byte{smokeSource: source, smokeIcon: icon} {
		if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s differs from what the conversion makes now (KB_UPDATE_FIXTURES=1 rewrites it): %v", path, err)
		}
	}
	if info, err := ScanGIF(icon); err != nil || len(info.Delays) != 6 {
		t.Fatalf("icon %+v %v", info, err)
	}
}
