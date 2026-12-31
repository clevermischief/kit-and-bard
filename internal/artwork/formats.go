package artwork

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"net/http"
)

const MaxBytes = 4 << 20

// Validate inspects only. It never resizes, decodes animation frames, renames
// formats or re-encodes a single byte of the original file.
func Validate(data []byte) (string, error) {
	if len(data) == 0 || len(data) > MaxBytes {
		return "", errors.New("artwork exceeds file limit")
	}
	mediaType := http.DetectContentType(data)
	var config image.Config
	var err error
	switch mediaType {
	case "image/gif":
		config, err = gif.DecodeConfig(bytes.NewReader(data))
	case "image/png":
		config, err = png.DecodeConfig(bytes.NewReader(data))
	case "image/jpeg":
		config, err = jpeg.DecodeConfig(bytes.NewReader(data))
	case "image/webp":
		config, err = webpConfig(data)
	default:
		return "", errors.New("unsupported artwork format")
	}
	if err != nil || config.Width < 1 || config.Height < 1 || config.Width > 4096 || config.Height > 4096 {
		return "", errors.New("invalid artwork dimensions")
	}
	return mediaType, nil
}

// WebP's RIFF headers expose dimensions without a new codec dependency.
func webpConfig(data []byte) (image.Config, error) {
	if len(data) < 25 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" || int64(binary.LittleEndian.Uint32(data[4:8]))+8 != int64(len(data)) {
		return image.Config{}, errors.New("invalid webp")
	}
	var width, height int
	switch string(data[12:16]) {
	case "VP8X":
		if len(data) < 30 {
			return image.Config{}, errors.New("invalid webp")
		}
		width, height = little24(data[24:27])+1, little24(data[27:30])+1
	case "VP8L":
		if data[20] != 0x2f {
			return image.Config{}, errors.New("invalid webp")
		}
		value := binary.LittleEndian.Uint32(data[21:25])
		width, height = int(value&0x3fff)+1, int((value>>14)&0x3fff)+1
	case "VP8 ":
		if len(data) < 30 {
			return image.Config{}, errors.New("invalid webp")
		}
		if !bytes.Equal(data[23:26], []byte{0x9d, 0x01, 0x2a}) {
			return image.Config{}, errors.New("invalid webp")
		}
		width, height = int(binary.LittleEndian.Uint16(data[26:28])&0x3fff), int(binary.LittleEndian.Uint16(data[28:30])&0x3fff)
	default:
		return image.Config{}, errors.New("invalid webp")
	}
	return image.Config{Width: width, Height: height}, nil
}

func little24(data []byte) int { return int(data[0]) | int(data[1])<<8 | int(data[2])<<16 }
