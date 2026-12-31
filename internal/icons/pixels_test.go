package icons

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"testing"
)

// still is a 16×16 PNG in one colour with the given pixels changed.
func still(t *testing.T, base color.NRGBA, changed map[image.Point]color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			img.SetNRGBA(x, y, base)
		}
	}
	for p, c := range changed {
		img.SetNRGBA(p.X, p.Y, c)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// animated is a 16×16 GIF whose frames are each one colour.
func animated(t *testing.T, colours ...color.Color) []byte {
	t.Helper()
	g := &gif.GIF{}
	for _, c := range colours {
		frame := image.NewPaletted(image.Rect(0, 0, 16, 16), color.Palette{color.Transparent, c})
		for i := range frame.Pix {
			frame.Pix[i] = 1
		}
		g.Image, g.Delay = append(g.Image, frame), append(g.Delay, 10)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func fingerprint(t *testing.T, data []byte) Pixels {
	t.Helper()
	p, err := Fingerprint(data)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

var (
	red   = color.NRGBA{R: 200, A: 255}
	green = color.NRGBA{G: 200, A: 255}
)

func TestFingerprintIgnoresHiddenColourOnly(t *testing.T) {
	clearRed := fingerprint(t, still(t, red, map[image.Point]color.NRGBA{{0, 0}: {R: 255}}))
	clearBlue := fingerprint(t, still(t, red, map[image.Point]color.NRGBA{{0, 0}: {B: 255}}))
	if clearRed.Hash != clearBlue.Hash || !bytes.Equal(clearRed.First[:4], []byte{0, 0, 0, 0}) {
		t.Fatal("fully transparent pixels must count as (0,0,0,0)")
	}
	faint := fingerprint(t, still(t, red, map[image.Point]color.NRGBA{{0, 0}: {R: 255, A: 1}}))
	if faint.Hash == clearRed.Hash || !bytes.Equal(faint.First[:4], []byte{255, 0, 0, 1}) {
		t.Fatal("a visible pixel keeps its exact RGBA")
	}
	if clearRed.Width != 16 || clearRed.Height != 16 || clearRed.Frames != 1 || len(clearRed.First) != 16*16*4 {
		t.Fatalf("pixels %d×%d, %d frames", clearRed.Width, clearRed.Height, clearRed.Frames)
	}
}

func TestFingerprintMatchesStillGIFAndPNG(t *testing.T) {
	if fingerprint(t, animated(t, red)).Hash != fingerprint(t, still(t, red, nil)).Hash {
		t.Fatal("the same still picture as GIF and PNG should match")
	}
}

func TestFingerprintAnimation(t *testing.T) {
	p := fingerprint(t, animated(t, red, green))
	if p.Frames != 2 || !bytes.Equal(p.First[:4], []byte{200, 0, 0, 255}) {
		t.Fatalf("frames %d, first pixel %v", p.Frames, p.First[:4])
	}
	if p.Hash == fingerprint(t, animated(t, red, red)).Hash || p.Hash == fingerprint(t, still(t, red, nil)).Hash {
		t.Fatal("an animation matches only the same frames")
	}
}

func TestFingerprintRefusesWhatIsNotAnIcon(t *testing.T) {
	big := image.NewNRGBA(image.Rect(0, 0, MaxSide+1, 1))
	var b bytes.Buffer
	if err := png.Encode(&b, big); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"too wide": b.Bytes(), "jpeg": {0xff, 0xd8, 0xff}, "empty": nil, "cut short": still(t, red, nil)[:40]} {
		if _, err := Fingerprint(data); err == nil {
			t.Errorf("%s: read as an icon", name)
		}
	}
}
