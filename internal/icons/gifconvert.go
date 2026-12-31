package icons

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/gif"
	"slices"
)

// Converting a moving GIF to a moving icon. The frames are composited as a player
// or browser shows them, shrunk exactly as Pixel Lab shrinks a still picture, and written with
// EncodeGIF. There is no frame limit; only the file size is (MaxGIFBytes).

// MaxShrinkWork bounds the source pixels averaged for one conversion: the window's area times
// the frames kept. A long GIF of a large picture asks for a bigger step or a shorter range.
const MaxShrinkWork = 1 << 30

var (
	ErrBadFrames    = errors.New("icons: frames out of range")
	ErrIconTooLarge = errors.New("icons: icon file over the size limit")
)

// Frames chooses the source frames: From to To, counted from 1, keeping every Every-th.
// Zero To is the last frame; zero From and Every are 1.
type Frames struct{ From, To, Every int }

// ConvertGIF makes a side×side moving icon from a GIF. Each kept frame shows for its own time
// plus that of the frames dropped after it, so the range keeps its speed. Delays under 2
// hundredths of a second count as 10, as browsers show them, and repeated frames merge.
func ConvertGIF(ctx context.Context, data []byte, fit Fit, pick Frames, side int) ([]byte, error) {
	info, err := ScanGIF(data)
	if err != nil {
		return nil, err
	}
	pick, err = pick.within(len(info.Delays))
	if err != nil {
		return nil, err
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil || len(g.Image) < pick.To {
		return nil, ErrNotGIF
	}
	w, h := g.Config.Width, g.Config.Height
	if s := windowArea(w, h, fit) * int64((pick.To-pick.From)/pick.Every+1); s > MaxShrinkWork {
		return nil, ErrGIFTooLarge
	}
	frames, err := composite(ctx, g, fit, pick, side)
	if err != nil {
		return nil, err
	}
	out, err := EncodeGIF(frames, side)
	if err != nil {
		return nil, err
	}
	if len(out) > MaxGIFBytes {
		return nil, ErrIconTooLarge
	}
	return out, nil
}

func (f Frames) within(n int) (Frames, error) {
	f.From, f.Every = max(f.From, 1), max(f.Every, 1)
	if f.To == 0 {
		f.To = n
	}
	if f.From > f.To || f.To > n {
		return Frames{}, ErrBadFrames
	}
	return f, nil
}

func windowArea(w, h int, fit Fit) int64 {
	if fit.Mode == FitBox {
		s := ClampSquare(w, h, fit.Square)
		return int64(s.Size) * int64(s.Size)
	}
	return int64(w) * int64(h)
}

// composite draws frames 1 to To on the GIF's screen and shrinks the ones kept.
func composite(ctx context.Context, g *gif.GIF, fit Fit, pick Frames, side int) ([]Frame, error) {
	w, h := g.Config.Width, g.Config.Height
	c := &gifCanvas{w: w, h: h, pix: make([]byte, w*h*4)}
	var out []Frame
	for i := range pick.To {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var saved []byte
		if disposal(g, i) == gif.DisposalPrevious {
			saved = bytes.Clone(c.pix)
		}
		r := g.Image[i].Bounds().Intersect(image.Rect(0, 0, w, h))
		c.draw(g.Image[i], r)
		at := i + 1 - pick.From
		switch {
		case at >= 0 && at%pick.Every == 0:
			px, err := Shrink(c.pix, w, h, fit, side)
			if err != nil {
				return nil, err
			}
			clip(px)
			out = append(out, Frame{Pix: px, Delay: shownFor(g, i)})
		case at > 0:
			out[len(out)-1].Delay += shownFor(g, i)
		}
		switch disposal(g, i) {
		case gif.DisposalBackground:
			c.clear(r)
		case gif.DisposalPrevious:
			c.pix = saved
		}
	}
	return mergeRepeats(out), nil
}

// shownFor is a frame's delay as browsers show it.
func shownFor(g *gif.GIF, i int) int {
	if i < len(g.Delay) && g.Delay[i] >= 2 {
		return g.Delay[i]
	}
	return 10
}

// clip makes every pixel fully clear or opaque, as EncodeGIF will, so repeats compare equal.
func clip(px []byte) {
	for i := 0; i < len(px); i += 4 {
		if px[i+3] < 128 {
			clear(px[i : i+4])
		} else {
			px[i+3] = 255
		}
	}
}

func mergeRepeats(frames []Frame) []Frame {
	out := frames[:0]
	for _, f := range frames {
		if n := len(out); n > 0 && slices.Equal(out[n-1].Pix, f.Pix) {
			out[n-1].Delay += f.Delay
			continue
		}
		out = append(out, f)
	}
	return out
}
