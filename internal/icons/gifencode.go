package icons

import (
	"bytes"
	"cmp"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"slices"
)

// Frame is one frame of a moving icon: side×side non-premultiplied RGBA and how long it
// shows, in hundredths of a second. Pixel Lab's GIF conversion makes them now; animated
// layers could make them later.
type Frame struct {
	Pix   []byte
	Delay int
}

// EncodeGIF writes frames as a looping GIF with one global palette: index 0 is transparent and
// at most 255 colours follow, merged by median cut when the frames hold more. A pixel at least
// half opaque is drawn, any other is clear, since a GIF has no partial transparency. Each frame
// clears before the next, so a clear pixel shows the screen behind it. The same frames always
// give the same file, so the same Yoto media ID.
func EncodeGIF(frames []Frame, side int) ([]byte, error) {
	counts, err := countColours(frames, side)
	if err != nil {
		return nil, err
	}
	palette, index := buildPalette(counts)
	g := &gif.GIF{Config: image.Config{ColorModel: palette, Width: side, Height: side}}
	for _, f := range frames {
		img := image.NewPaletted(image.Rect(0, 0, side, side), palette)
		for i := 0; i < len(f.Pix); i += 4 {
			if f.Pix[i+3] >= 128 {
				img.Pix[i/4] = index[[3]byte{f.Pix[i], f.Pix[i+1], f.Pix[i+2]}]
			}
		}
		g.Image = append(g.Image, img)
		g.Delay = append(g.Delay, f.Delay)
		g.Disposal = append(g.Disposal, gif.DisposalBackground)
	}
	var out bytes.Buffer
	if err := gif.EncodeAll(&out, g); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// countColours counts the drawn pixels of each colour across every frame.
func countColours(frames []Frame, side int) (map[[3]byte]int, error) {
	if len(frames) == 0 || side < 1 {
		return nil, errors.New("icons: no frames")
	}
	counts := map[[3]byte]int{}
	for _, f := range frames {
		if len(f.Pix) != side*side*4 {
			return nil, errors.New("icons: frame is not the icon's size")
		}
		for i := 0; i < len(f.Pix); i += 4 {
			if f.Pix[i+3] >= 128 {
				counts[[3]byte{f.Pix[i], f.Pix[i+1], f.Pix[i+2]}]++
			}
		}
	}
	return counts, nil
}

type weighted struct {
	c [3]byte
	n int
}

// buildPalette is the transparent entry then the colours, sorted, with each drawn colour's
// index. More than 255 colours are reduced by median cut, each mapped to its box's average.
func buildPalette(counts map[[3]byte]int) (color.Palette, map[[3]byte]uint8) {
	all := make([]weighted, 0, len(counts))
	for c, n := range counts {
		all = append(all, weighted{c, n})
	}
	slices.SortFunc(all, func(a, b weighted) int { return cmpColour(a.c, b.c) })
	boxes := [][]weighted{all}
	for len(boxes) < 255 {
		i := widestBox(boxes)
		if i < 0 {
			break
		}
		lo, hi := splitBox(boxes[i])
		boxes = append(boxes[:i], append([][]weighted{lo, hi}, boxes[i+1:]...)...)
	}
	type entry struct {
		c       [3]byte
		members []weighted
	}
	entries := make([]entry, 0, len(boxes))
	for _, box := range boxes {
		if len(box) > 0 {
			entries = append(entries, entry{boxAverage(box), box})
		}
	}
	slices.SortStableFunc(entries, func(a, b entry) int { return cmpColour(a.c, b.c) })
	palette := color.Palette{color.NRGBA{}}
	index := make(map[[3]byte]uint8, len(counts))
	for _, e := range entries {
		at := slices.IndexFunc(palette[1:], func(p color.Color) bool { return p == color.Color(color.NRGBA{e.c[0], e.c[1], e.c[2], 255}) })
		if at < 0 {
			palette = append(palette, color.NRGBA{e.c[0], e.c[1], e.c[2], 255})
			at = len(palette) - 2
		}
		for _, m := range e.members {
			index[m.c] = uint8(at + 1)
		}
	}
	return palette, index
}

// widestBox is the box to split next: the widest channel range weighted by its pixels, the
// first on a tie; -1 when none can be split.
func widestBox(boxes [][]weighted) int {
	best, at := 0, -1
	for i, box := range boxes {
		if len(box) < 2 {
			continue
		}
		_, r := boxChannel(box)
		total := 0
		for _, w := range box {
			total += w.n
		}
		if score := (r + 1) * total; score > best {
			best, at = score, i
		}
	}
	return at
}

// boxChannel is the channel with the widest range in a box, and that range.
func boxChannel(box []weighted) (channel, span int) {
	for ch := range 3 {
		lo, hi := 255, 0
		for _, w := range box {
			lo, hi = min(lo, int(w.c[ch])), max(hi, int(w.c[ch]))
		}
		if hi-lo > span || ch == 0 {
			channel, span = ch, hi-lo
		}
	}
	return channel, span
}

// splitBox splits at the weighted median of its widest channel.
func splitBox(box []weighted) ([]weighted, []weighted) {
	ch, _ := boxChannel(box)
	sorted := slices.Clone(box)
	slices.SortStableFunc(sorted, func(a, b weighted) int {
		return cmp.Or(cmp.Compare(a.c[ch], b.c[ch]), cmpColour(a.c, b.c))
	})
	total, run := 0, 0
	for _, w := range sorted {
		total += w.n
	}
	cut := 1
	for i, w := range sorted[:len(sorted)-1] {
		run += w.n
		cut = i + 1
		if 2*run >= total {
			break
		}
	}
	return sorted[:cut], sorted[cut:]
}

func boxAverage(box []weighted) [3]byte {
	var sum [3]int
	total := 0
	for _, w := range box {
		for ch := range 3 {
			sum[ch] += int(w.c[ch]) * w.n
		}
		total += w.n
	}
	var out [3]byte
	for ch := range 3 {
		out[ch] = byte((sum[ch] + total/2) / total)
	}
	return out
}

func cmpColour(a, b [3]byte) int {
	return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1]), cmp.Compare(a[2], b[2]))
}
