package artwork

import (
	"bytes"
	"image"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math"

	"github.com/gen2brain/webp"
)

// makeTile is the dashboard copy of a validated original: scaled to at most width
// pixels across and kept in shape, as lossy WebP with any transparency kept. nil means the
// original is served as it is: an animated GIF, a WebP original, or one the copy would not
// make smaller.
func makeTile(data []byte, mediaType string, width int) ([]byte, error) {
	img, err := stillImage(data, mediaType)
	if err != nil || img == nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := webp.Encode(&out, shrink(img, width), webp.Options{Quality: tileQuality, Method: webp.DefaultMethod}); err != nil {
		return nil, err
	}
	if out.Len() >= len(data) {
		return nil, nil
	}
	return out.Bytes(), nil
}

// stillImage decodes a single picture; nil for animation and formats a tile leaves alone.
func stillImage(data []byte, mediaType string) (image.Image, error) {
	reader := bytes.NewReader(data)
	switch mediaType {
	case "image/png":
		return png.Decode(reader)
	case "image/jpeg":
		return jpeg.Decode(reader)
	case "image/gif":
		all, err := gif.DecodeAll(reader)
		if err != nil || len(all.Image) != 1 {
			return nil, err
		}
		// A frame may be smaller than the picture; it is drawn where the file puts it.
		frame := all.Image[0]
		canvas := image.NewRGBA(image.Rect(0, 0, all.Config.Width, all.Config.Height))
		draw.Draw(canvas, frame.Bounds(), frame, frame.Bounds().Min, draw.Src)
		return canvas, nil
	}
	return nil, nil
}

// shrink scales img down to width pixels across, keeping its shape, by averaging the
// source pixels under each new one. The average is of premultiplied colour, so a
// transparent edge does not darken. An image no wider is returned unchanged.
func shrink(img image.Image, width int) image.Image {
	b := img.Bounds()
	if width < 1 || b.Dx() <= width {
		return img
	}
	height := max(1, (b.Dy()*width+b.Dx()/2)/b.Dx())
	src := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(src, src.Bounds(), img, b.Min, draw.Src)
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	cols, rows := taps(width, b.Dx()), taps(height, b.Dy())
	for y, row := range rows {
		for x, col := range cols {
			average(dst.Pix[dst.PixOffset(x, y):], src, row, col)
		}
	}
	return dst
}

// tap is one source pixel's share of a new pixel along one axis.
type tap struct {
	at     int
	weight float64
}

// taps lists, for each of n new pixels, the source pixels it covers and how much of each.
func taps(n, source int) [][]tap {
	scale := float64(source) / float64(n)
	out := make([][]tap, n)
	for i := range out {
		start, end := float64(i)*scale, float64(i+1)*scale
		for j := int(start); j < source && float64(j) < end; j++ {
			if share := math.Min(end, float64(j+1)) - math.Max(start, float64(j)); share > 0 {
				out[i] = append(out[i], tap{at: j, weight: share / scale})
			}
		}
	}
	return out
}

func average(out []byte, src *image.RGBA, rows, cols []tap) {
	var sum [4]float64
	for _, row := range rows {
		line := src.Pix[row.at*src.Stride:]
		for _, col := range cols {
			share, pixel := row.weight*col.weight, line[col.at*4:col.at*4+4]
			for channel := range sum {
				sum[channel] += share * float64(pixel[channel])
			}
		}
	}
	for channel, value := range sum {
		out[channel] = uint8(math.Min(255, math.Round(value)))
	}
}
