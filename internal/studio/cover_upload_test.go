package studio

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"testing"
	"time"
)

func TestUploadCoverSendsPNGOrJPEGOnly(t *testing.T) {
	up := &fakeUploader{}
	now := time.UnixMilli(1800000000000)
	s, _ := newSaveService(t, up, nil, &now)
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewNRGBA(image.Rect(0, 0, 25, 40))); err != nil {
		t.Fatal(err)
	}
	got, err := s.uploadCover(t.Context(), picture.Bytes())
	if err != nil || got != "https://card-content.yotoplay.com/c1" || up.files[0] != "image/png" {
		t.Fatalf("%q %v %v", got, err, up.files)
	}
	for _, bad := range [][]byte{nil, []byte("GIF89a not allowed"), make([]byte, MaxCoverBytes+1)} {
		if _, err := s.uploadCover(t.Context(), bad); !errors.Is(err, ErrCoverInvalid) {
			t.Fatalf("%d bytes: %v", len(bad), err)
		}
	}
	if len(up.sent) != 1 {
		t.Fatalf("a refused picture reached Yoto: %d sends", len(up.sent))
	}
}
