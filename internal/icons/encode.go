package icons

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
)

// Pixel Lab's icons. The size is one constant until larger icons are verified.
const (
	Side = 16
	// MaxGIFBytes caps a moving icon's file, as a guard for requests and storage; there is no
	// frame limit. At 16×16 it holds roughly 700 to 1,700 frames.
	MaxGIFBytes = 256 << 10
)

// EncodePNG writes side×side non-premultiplied RGBA as a PNG that always has an alpha
// channel: Yoto refuses one without, and image/png leaves it out of an opaque
// picture. Fully transparent pixels are written as (0,0,0,0), so the same drawing
// always gives the same file and media ID.
func EncodePNG(pix []byte, side int) ([]byte, error) {
	if side < 1 || side > MaxSide || len(pix) != side*side*4 {
		return nil, errors.New("icon pixels are not the icon's size")
	}
	var raw bytes.Buffer
	for y := range side {
		raw.WriteByte(0) // no filter
		for x := range side {
			p := pix[(y*side+x)*4:][:4]
			if p[3] == 0 {
				p = []byte{0, 0, 0, 0}
			}
			raw.Write(p)
		}
	}
	var packed bytes.Buffer
	z, _ := zlib.NewWriterLevel(&packed, zlib.BestCompression) // the level is valid
	_, _ = z.Write(raw.Bytes())                                // a bytes.Buffer does not fail
	_ = z.Close()

	var out bytes.Buffer
	out.WriteString("\x89PNG\r\n\x1a\n")
	header := make([]byte, 13)
	binary.BigEndian.PutUint32(header[0:], uint32(side))
	binary.BigEndian.PutUint32(header[4:], uint32(side))
	header[8], header[9] = 8, 6 // 8 bits a channel, RGBA
	writeChunk(&out, "IHDR", header)
	writeChunk(&out, "IDAT", packed.Bytes())
	writeChunk(&out, "IEND", nil)
	return out.Bytes(), nil
}

func writeChunk(out *bytes.Buffer, kind string, data []byte) {
	_ = binary.Write(out, binary.BigEndian, uint32(len(data)))
	crc := crc32.NewIEEE()
	_, _ = crc.Write([]byte(kind))
	_, _ = crc.Write(data)
	out.WriteString(kind)
	out.Write(data)
	_ = binary.Write(out, binary.BigEndian, crc.Sum32())
}

// MediaID is the media ID Yoto gives an uploaded icon file: its SHA-256 in base64url,
// so a file the account already has can be found without uploading it.
func MediaID(file []byte) string {
	sum := sha256.Sum256(file)
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
