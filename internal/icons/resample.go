package icons

import (
	"errors"
	"math"
)

// Shrinking a picture to an icon, as Pixel Lab does in the browser (pixel-resample.ts).
// Each icon pixel is the area average of the source pixels under it, with colour weighted by
// alpha. The arithmetic follows the browser's order in float64 and rounds half up, so both
// give the same pixels; pixel-resample.golden.json holds the cases both check.

// Fits, as the browser names them.
const (
	FitBox     = "box"
	FitContain = "contain"
	FitCrop    = "crop"
	FitStretch = "stretch"
)

// Square is the window "box" takes, in the picture's pixels.
type Square struct{ X, Y, Size int }

// Fit is how a picture becomes an icon. Square is used only by FitBox; nil there is the
// whole centre square.
type Fit struct {
	Mode   string
	Square *Square
}

// ErrBadFit is a fit the browser would not send.
var ErrBadFit = errors.New("icons: unknown fit")

type area struct {
	sx, sy, sw, sh float64 // source rectangle, may be fractional
	ox, oy, dw, dh int     // where it lands in the icon
}

// Shrink makes a side×side icon from w×h non-premultiplied RGBA.
func Shrink(src []byte, w, h int, fit Fit, side int) ([]byte, error) {
	if w < 1 || h < 1 || side < 1 || len(src) != w*h*4 {
		return nil, errors.New("icons: not a picture")
	}
	a, err := placement(w, h, fit, side)
	if err != nil {
		return nil, err
	}
	out := make([]byte, side*side*4)
	pic := picture{pix: src, w: w, h: h}
	for dy := range a.dh {
		y0, y1 := a.sy+float64(dy)*a.sh/float64(a.dh), a.sy+float64(dy+1)*a.sh/float64(a.dh)
		for dx := range a.dw {
			x0, x1 := a.sx+float64(dx)*a.sw/float64(a.dw), a.sx+float64(dx+1)*a.sw/float64(a.dw)
			pic.average(x0, x1, y0, y1, out[((a.oy+dy)*side+a.ox+dx)*4:])
		}
	}
	return out, nil
}

func placement(w, h int, fit Fit, side int) (area, error) {
	whole := area{dw: side, dh: side}
	switch fit.Mode {
	case FitBox:
		s := ClampSquare(w, h, fit.Square)
		whole.sx, whole.sy, whole.sw, whole.sh = float64(s.X), float64(s.Y), float64(s.Size), float64(s.Size)
	case FitStretch:
		whole.sw, whole.sh = float64(w), float64(h)
	case FitCrop:
		s := float64(min(w, h))
		whole.sx, whole.sy, whole.sw, whole.sh = (float64(w)-s)/2, (float64(h)-s)/2, s, s
	case FitContain:
		dw, dh := side, side
		if w < h {
			dw = max(1, roundHalfUp(float64(w*side)/float64(h)))
		}
		if h < w {
			dh = max(1, roundHalfUp(float64(h*side)/float64(w)))
		}
		return area{sw: float64(w), sh: float64(h), ox: (side - dw) / 2, oy: (side - dh) / 2, dw: dw, dh: dh}, nil
	default:
		return area{}, ErrBadFit
	}
	return whole, nil
}

// ClampSquare keeps the window inside the picture, in whole pixels; nil is the whole centre square.
func ClampSquare(w, h int, s *Square) Square {
	most := min(w, h)
	if s == nil {
		return Square{X: (w - most) / 2, Y: (h - most) / 2, Size: most}
	}
	x := min(max(0, s.X), w-1)
	y := min(max(0, s.Y), h-1)
	return Square{X: x, Y: y, Size: max(1, min(s.Size, w-x, h-y))}
}

type picture struct {
	pix  []byte
	w, h int
}

// average writes the area average of [x0, x1) × [y0, y1) to dst.
func (src picture) average(x0, x1, y0, y1 float64, dst []byte) {
	var weight, alpha, r, g, b float64
	for iy := int(math.Floor(y0)); iy < int(math.Ceil(y1)); iy++ {
		wy := math.Min(y1, float64(iy+1)) - math.Max(y0, float64(iy))
		for ix := int(math.Floor(x0)); ix < int(math.Ceil(x1)); ix++ {
			cw := (math.Min(x1, float64(ix+1)) - math.Max(x0, float64(ix))) * wy
			var p [4]byte
			if ix >= 0 && iy >= 0 && ix < src.w && iy < src.h {
				copy(p[:], src.pix[(iy*src.w+ix)*4:])
			}
			wa := cw * float64(p[3])
			weight += cw
			alpha += wa
			r += wa * float64(p[0])
			g += wa * float64(p[1])
			b += wa * float64(p[2])
		}
	}
	a := 0
	if weight > 0 {
		a = roundHalfUp(alpha / weight)
	}
	if a == 0 {
		copy(dst, []byte{0, 0, 0, 0})
		return
	}
	copy(dst, []byte{byte(roundHalfUp(r / alpha)), byte(roundHalfUp(g / alpha)), byte(roundHalfUp(b / alpha)), byte(a)})
}

// roundHalfUp is JavaScript's Math.round for the values here.
func roundHalfUp(v float64) int { return int(math.Floor(v + 0.5)) }
