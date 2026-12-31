package icons

import (
	"encoding/binary"
	"errors"
)

// Limits on a GIF Pixel Lab converts: memory, not a frame count, bounds it.
const (
	MaxPictureSide = 4096     // a side of the GIF's screen
	MaxFrameArea   = 64 << 20 // the sum of every frame's width × height, decoded one byte a pixel
)

var (
	ErrNotGIF       = errors.New("icons: not a GIF")
	ErrGIFTooLarge  = errors.New("icons: GIF too large to convert")
	errGIFTruncated = errors.New("icons: GIF cut short")
)

// GIFInfo is what a GIF's headers say, read without decompressing any frame.
type GIFInfo struct {
	Width, Height int
	Delays        []int // per frame, in hundredths of a second as written
	Area          int64 // the sum of every frame's width × height
}

// ScanGIF reads a GIF's screen size, frames and delays from its block headers, and refuses one
// whose decoding would need more than the limits allow before anything is decoded.
func ScanGIF(b []byte) (GIFInfo, error) {
	if len(b) < 13 || (string(b[:6]) != "GIF87a" && string(b[:6]) != "GIF89a") {
		return GIFInfo{}, ErrNotGIF
	}
	info := GIFInfo{Width: int(binary.LittleEndian.Uint16(b[6:])), Height: int(binary.LittleEndian.Uint16(b[8:]))}
	if info.Width < 1 || info.Height < 1 {
		return GIFInfo{}, ErrNotGIF
	}
	if info.Width > MaxPictureSide || info.Height > MaxPictureSide {
		return GIFInfo{}, ErrGIFTooLarge
	}
	s := gifScan{b: b, i: 13 + colourTable(b[10]), info: info}
	for s.i < len(b) && (b[s.i] == 0x21 || b[s.i] == 0x2c) {
		if err := s.block(); err != nil {
			return GIFInfo{}, err
		}
		if s.i > len(b) {
			return GIFInfo{}, errGIFTruncated
		}
	}
	if len(s.info.Delays) == 0 {
		return GIFInfo{}, ErrNotGIF
	}
	return s.info, nil
}

type gifScan struct {
	b     []byte
	i     int
	delay int // from the last graphic control extension, for the next frame
	info  GIFInfo
}

// block reads the extension or image descriptor at i and moves past it.
func (s *gifScan) block() error {
	b, i := s.b, s.i
	if b[i] == 0x21 {
		if i+7 < len(b) && b[i+1] == 0xf9 && b[i+2] == 4 {
			s.delay = int(binary.LittleEndian.Uint16(b[i+4:]))
		}
		s.i = skipBlocks(b, i+2)
		return nil
	}
	if i+10 > len(b) {
		return errGIFTruncated
	}
	s.info.Area += int64(binary.LittleEndian.Uint16(b[i+5:])) * int64(binary.LittleEndian.Uint16(b[i+7:]))
	if s.info.Area > MaxFrameArea {
		return ErrGIFTooLarge
	}
	s.info.Delays = append(s.info.Delays, s.delay)
	s.delay = 0
	s.i = skipBlocks(b, i+10+colourTable(b[i+9])+1)
	return nil
}

func colourTable(flags byte) int {
	if flags&0x80 == 0 {
		return 0
	}
	return 3 << ((flags & 7) + 1)
}

// skipBlocks passes data sub-blocks from i to just after their terminator; past the end
// when they are cut short.
func skipBlocks(b []byte, i int) int {
	for i < len(b) && b[i] != 0 {
		i += int(b[i]) + 1
	}
	return i + 1
}
