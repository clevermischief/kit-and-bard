package icons

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"hash"
	"image"
	"image/color"
	"image/gif"
	"image/png"
)

// Pixels is what an icon's image looks like: enough to find icons that are identical, or
// nearly so, whatever their reference.
type Pixels struct {
	Hash   string // hex SHA-256 of the size, every frame's pixels and its delay
	Width  int
	Height int
	Frames int    // 1 for a still image
	First  []byte // the first frame, Width×Height non-premultiplied RGBA
}

const (
	MaxSide = 64 // icons are 16×16 (perhaps 20×20 on newer players); larger is refused
	// MaxIconPixels bounds the decoded frames of one icon (width × height × frames), not their
	// number: a moving icon may be long. 16 million is 65,536 frames of 16×16.
	MaxIconPixels = 16 << 20
)

// Fingerprint reads a PNG or GIF icon. Fully transparent pixels count as (0,0,0,0); every
// other pixel keeps its exact RGBA. The size is checked before anything is decoded.
func Fingerprint(data []byte) (Pixels, error) {
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return stillPixels(data)
	case bytes.HasPrefix(data, []byte("GIF8")):
		return gifPixels(data)
	}
	return Pixels{}, errors.New("icon is not a PNG or GIF")
}

func stillPixels(data []byte) (Pixels, error) {
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return Pixels{}, err
	}
	if err := checkSize(config); err != nil {
		return Pixels{}, err
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return Pixels{}, err
	}
	frame := make([]byte, 0, config.Width*config.Height*4)
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			frame = appendPixel(frame, color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA))
		}
	}
	h := newHash(config.Width, config.Height, 1)
	h.frame(0, frame)
	return Pixels{Hash: h.sum(), Width: config.Width, Height: config.Height, Frames: 1, First: frame}, nil
}

// gifPixels draws each frame over the ones before it, as a player shows them. GIF pixels
// are either fully transparent or opaque, so drawing is copying the opaque ones.
func gifPixels(data []byte) (Pixels, error) {
	config, err := gif.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return Pixels{}, err
	}
	if err := checkSize(config); err != nil {
		return Pixels{}, err
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		return Pixels{}, err
	}
	if len(g.Image) == 0 || int64(len(g.Image))*int64(config.Width*config.Height) > MaxIconPixels {
		return Pixels{}, errors.New("icon has too many frames")
	}
	c := &gifCanvas{w: config.Width, h: config.Height, pix: make([]byte, config.Width*config.Height*4)}
	h := newHash(c.w, c.h, len(g.Image))
	var first []byte
	for i, frame := range g.Image {
		var saved []byte
		if disposal(g, i) == gif.DisposalPrevious {
			saved = bytes.Clone(c.pix)
		}
		r := frame.Bounds().Intersect(image.Rect(0, 0, c.w, c.h))
		c.draw(frame, r)
		h.frame(delay(g, i), c.pix) // 0 for a single frame, so a still GIF matches its PNG
		if i == 0 {
			first = bytes.Clone(c.pix)
		}
		switch disposal(g, i) {
		case gif.DisposalBackground:
			c.clear(r)
		case gif.DisposalPrevious:
			c.pix = saved
		}
	}
	return Pixels{Hash: h.sum(), Width: c.w, Height: c.h, Frames: len(g.Image), First: first}, nil
}

// gifCanvas is the picture a GIF shows after each frame.
type gifCanvas struct {
	w, h int
	pix  []byte
}

// draw copies a frame's opaque pixels, converting each palette entry once.
func (c *gifCanvas) draw(frame *image.Paletted, r image.Rectangle) {
	colours := make([][4]byte, 256)
	for i, p := range frame.Palette {
		px := color.NRGBAModel.Convert(p).(color.NRGBA)
		colours[i] = [4]byte{px.R, px.G, px.B, px.A}
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := frame.Pix[frame.PixOffset(r.Min.X, y):]
		for x := r.Min.X; x < r.Max.X; x++ {
			if px := colours[row[x-r.Min.X]]; px[3] != 0 {
				copy(c.pix[(y*c.w+x)*4:], px[:])
			}
		}
	}
}

func (c *gifCanvas) clear(r image.Rectangle) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		clear(c.pix[(y*c.w+r.Min.X)*4 : (y*c.w+r.Max.X)*4])
	}
}

func checkSize(c image.Config) error {
	if c.Width < 1 || c.Height < 1 || c.Width > MaxSide || c.Height > MaxSide {
		return errors.New("icon is larger than an icon can be")
	}
	return nil
}

func disposal(g *gif.GIF, i int) byte {
	if i < len(g.Disposal) {
		return g.Disposal[i]
	}
	return gif.DisposalNone
}

func delay(g *gif.GIF, i int) int {
	if len(g.Image) > 1 && i < len(g.Delay) {
		return g.Delay[i]
	}
	return 0
}

// appendPixel adds one pixel, a fully transparent one as (0,0,0,0).
func appendPixel(dst []byte, c color.NRGBA) []byte {
	if c.A == 0 {
		return append(dst, 0, 0, 0, 0)
	}
	return append(dst, c.R, c.G, c.B, c.A)
}

// pixelHash hashes the size, then each frame's delay and pixels, as they come.
type pixelHash struct{ h hash.Hash }

func newHash(w, h, frames int) *pixelHash {
	p := &pixelHash{h: sha256.New()}
	var head []byte
	head = binary.BigEndian.AppendUint32(head, uint32(w))
	head = binary.BigEndian.AppendUint32(head, uint32(h))
	head = binary.BigEndian.AppendUint32(head, uint32(frames))
	p.h.Write(head)
	return p
}

func (p *pixelHash) frame(delay int, pixels []byte) {
	p.h.Write(binary.BigEndian.AppendUint32(nil, uint32(max(delay, 0))))
	p.h.Write(pixels)
}

func (p *pixelHash) sum() string { return hex.EncodeToString(p.h.Sum(nil)) }
