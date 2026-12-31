package icons

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"math/rand/v2"
	"slices"
	"testing"
)

var (
	brick = color.NRGBA{214, 66, 50, 255}
	sky   = color.NRGBA{37, 99, 235, 255}
)

// movingGIF makes a side×side GIF whose frames are filled with these colours.
func movingGIF(t *testing.T, side int, delays []int, fills ...color.Color) []byte {
	t.Helper()
	g := &gif.GIF{}
	for i, c := range fills {
		img := image.NewPaletted(image.Rect(0, 0, side, side), color.Palette{color.Transparent, c})
		for p := range img.Pix {
			img.Pix[p] = 1
		}
		g.Image = append(g.Image, img)
		g.Delay = append(g.Delay, delays[i%len(delays)])
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func decoded(t *testing.T, data []byte) *gif.GIF {
	t.Helper()
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func colourAt(g *gif.GIF, frame, x, y int) color.NRGBA {
	return color.NRGBAModel.Convert(g.Image[frame].At(x, y)).(color.NRGBA)
}

func TestScanGIFReadsHeadersOnly(t *testing.T) {
	info, err := ScanGIF(movingGIF(t, 32, []int{5, 0, 20}, brick, sky, brick))
	if err != nil || info.Width != 32 || info.Height != 32 || !slices.Equal(info.Delays, []int{5, 0, 20}) || info.Area != 3*32*32 {
		t.Fatalf("info %+v %v", info, err)
	}
	huge := []byte("GIF89a\x60\xea\x10\x00\x00\x00\x00")
	if _, err := ScanGIF(huge); !errors.Is(err, ErrGIFTooLarge) {
		t.Fatal("a 60,000-pixel screen", err)
	}
	// A small file whose frames claim 4096×4096 each runs out of area budget before decoding.
	claims := []byte("GIF89a\x00\x10\x00\x10\x00\x00\x00")
	for range 5 {
		claims = append(claims, 0x2c, 0, 0, 0, 0)
		claims = binary.LittleEndian.AppendUint16(claims, 4096)
		claims = binary.LittleEndian.AppendUint16(claims, 4096)
		claims = append(claims, 0, 2, 0)
	}
	if _, err := ScanGIF(claims); !errors.Is(err, ErrGIFTooLarge) {
		t.Fatal("claimed area", err)
	}
	if _, err := ScanGIF([]byte("\x89PNG\r\n\x1a\n.....")); !errors.Is(err, ErrNotGIF) {
		t.Fatal("PNG", err)
	}
	whole := movingGIF(t, 32, []int{5}, brick, sky)
	if _, err := ScanGIF(whole[:len(whole)-40]); err == nil {
		t.Fatal("cut short")
	}
}

func TestConvertGIFKeepsTimeAcrossChosenFrames(t *testing.T) {
	src := movingGIF(t, 32, []int{10}, brick, sky, brick, brick, sky, sky)
	out, err := ConvertGIF(t.Context(), src, Fit{Mode: FitContain}, Frames{From: 2, To: 5, Every: 2}, Side)
	if err != nil {
		t.Fatal(err)
	}
	g := decoded(t, out)
	if len(g.Image) != 2 || !slices.Equal(g.Delay, []int{20, 20}) || colourAt(g, 0, 8, 8) != sky || colourAt(g, 1, 8, 8) != brick {
		t.Fatalf("frames %d delays %v", len(g.Image), g.Delay)
	}
	if g.Config.Width != Side || g.LoopCount != 0 {
		t.Fatalf("config %+v loop %d", g.Config, g.LoopCount)
	}
	again, _ := ConvertGIF(t.Context(), src, Fit{Mode: FitContain}, Frames{From: 2, To: 5, Every: 2}, Side)
	if !bytes.Equal(out, again) {
		t.Fatal("the same GIF must give the same file, so the same media ID")
	}
	for _, bad := range []Frames{{From: 4, To: 3}, {To: 7}, {From: 9}} {
		if _, err := ConvertGIF(t.Context(), src, Fit{Mode: FitContain}, bad, Side); !errors.Is(err, ErrBadFrames) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
}

func TestConvertGIFMergesRepeatsAndShortDelays(t *testing.T) {
	out, err := ConvertGIF(t.Context(), movingGIF(t, 16, []int{0, 1, 30}, brick, brick, sky), Fit{Mode: FitStretch}, Frames{}, Side)
	if err != nil {
		t.Fatal(err)
	}
	if g := decoded(t, out); len(g.Image) != 2 || !slices.Equal(g.Delay, []int{20, 30}) {
		t.Fatalf("frames %d delays %v", len(g.Image), g.Delay)
	}
}

// TestConvertGIFFollowsDisposal draws a brick screen, then a sky square restored afterwards,
// then a clear frame: the last shows brick again, as a browser shows it.
func TestConvertGIFFollowsDisposal(t *testing.T) {
	pal := color.Palette{color.Transparent, brick, sky}
	full := image.NewPaletted(image.Rect(0, 0, 16, 16), pal)
	for i := range full.Pix {
		full.Pix[i] = 1
	}
	square := image.NewPaletted(image.Rect(4, 4, 12, 12), pal)
	for i := range square.Pix {
		square.Pix[i] = 2
	}
	empty := image.NewPaletted(image.Rect(0, 0, 1, 1), pal)
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, &gif.GIF{Image: []*image.Paletted{full, square, empty}, Delay: []int{10, 10, 10},
		Disposal: []byte{gif.DisposalNone, gif.DisposalPrevious, gif.DisposalNone}}); err != nil {
		t.Fatal(err)
	}
	out, err := ConvertGIF(t.Context(), b.Bytes(), Fit{Mode: FitStretch}, Frames{}, Side)
	if err != nil {
		t.Fatal(err)
	}
	g := decoded(t, out)
	if len(g.Image) != 3 || colourAt(g, 1, 8, 8) != sky || colourAt(g, 1, 0, 0) != brick || colourAt(g, 2, 8, 8) != brick {
		t.Fatalf("frames %d: %v %v %v", len(g.Image), colourAt(g, 1, 8, 8), colourAt(g, 1, 0, 0), colourAt(g, 2, 8, 8))
	}
}

func TestLongIconsHaveNoFrameLimitOnlyASizeLimit(t *testing.T) {
	fills := make([]color.Color, 1000)
	for i := range fills {
		fills[i] = []color.Color{brick, sky}[i%2]
	}
	out, err := ConvertGIF(t.Context(), movingGIF(t, 16, []int{5}, fills...), Fit{Mode: FitBox}, Frames{}, Side)
	if err != nil || len(out) > MaxGIFBytes {
		t.Fatalf("%d bytes: %v", len(out), err)
	}
	p, err := Fingerprint(out)
	if err != nil || p.Frames != 1000 {
		t.Fatalf("fingerprint %d frames: %v", p.Frames, err)
	}

	noise := rand.New(rand.NewPCG(1, 2))
	g := &gif.GIF{}
	for range 1200 {
		pal := make(color.Palette, 256)
		for i := range pal {
			pal[i] = color.NRGBA{uint8(noise.IntN(256)), uint8(noise.IntN(256)), uint8(noise.IntN(256)), 255}
		}
		img := image.NewPaletted(image.Rect(0, 0, 16, 16), pal)
		for i := range img.Pix {
			img.Pix[i] = uint8(noise.IntN(256))
		}
		g.Image, g.Delay = append(g.Image, img), append(g.Delay, 5)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	if _, err := ConvertGIF(t.Context(), b.Bytes(), Fit{Mode: FitStretch}, Frames{}, Side); !errors.Is(err, ErrIconTooLarge) {
		t.Fatal("1,200 frames of noise should be over 256 KiB:", err)
	}
	if out, err := ConvertGIF(t.Context(), b.Bytes(), Fit{Mode: FitStretch}, Frames{Every: 4}, Side); err != nil || len(decoded(t, out).Image) != 300 {
		t.Fatal("a larger step fits:", err)
	}
}

func TestEncodeGIFMergesColoursPastAPalette(t *testing.T) {
	frames := make([]Frame, 2)
	for f := range frames {
		px := make([]byte, Side*Side*4)
		for i := range Side * Side {
			px[i*4], px[i*4+1], px[i*4+2], px[i*4+3] = byte(i), byte(f*100), byte(255-i), 255
		}
		frames[f] = Frame{Pix: px, Delay: 10}
	}
	frames[1].Pix[3] = 100 // under half opaque: clear
	out, err := EncodeGIF(frames, Side)
	if err != nil {
		t.Fatal(err)
	}
	g := decoded(t, out)
	pal := g.Config.ColorModel.(color.Palette)
	if len(pal) > 256 || len(g.Image) != 2 || colourAt(g, 1, 0, 0).A != 0 || colourAt(g, 0, 0, 0).A != 255 {
		t.Fatalf("palette %d, frames %d", len(pal), len(g.Image))
	}
	if again, _ := EncodeGIF(frames, Side); !bytes.Equal(out, again) {
		t.Fatal("encoding is not deterministic")
	}
}
