package icons

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"image/png"
	"testing"
)

func TestEncodePNGKeepsAlphaWhenOpaque(t *testing.T) {
	pix := bytes.Repeat([]byte{200, 10, 30, 255}, Side*Side)
	file, err := EncodePNG(pix, Side)
	if err != nil {
		t.Fatal(err)
	}
	if file[25] != 6 {
		t.Fatalf("colour type %d, want 6 (RGBA)", file[25])
	}
	if _, err := png.Decode(bytes.NewReader(file)); err != nil {
		t.Fatalf("not a valid PNG: %v", err)
	}
	p, err := Fingerprint(file)
	if err != nil || !bytes.Equal(p.First, pix) || p.Width != Side || p.Frames != 1 {
		t.Errorf("read back %+v, %v", p, err)
	}
}

func TestEncodePNGClearsHiddenColour(t *testing.T) {
	a := make([]byte, Side*Side*4)
	b := bytes.Clone(a)
	b[0], b[1], b[2] = 9, 9, 9 // still fully transparent
	a[7], b[7] = 128, 128      // one half-transparent pixel, kept exactly
	fa, _ := EncodePNG(a, Side)
	fb, _ := EncodePNG(b, Side)
	if !bytes.Equal(fa, fb) || MediaID(fa) != MediaID(fb) {
		t.Error("a hidden colour changed the file")
	}
}

func TestEncodePNGRefusesWrongSize(t *testing.T) {
	for _, n := range []int{0, Side*Side*4 - 1, Side*Side*4 + 4} {
		if _, err := EncodePNG(make([]byte, n), Side); err == nil {
			t.Errorf("%d bytes accepted", n)
		}
	}
}

func TestMediaID(t *testing.T) {
	sum := sha256.Sum256([]byte("icon"))
	if got := MediaID([]byte("icon")); got != base64.RawURLEncoding.EncodeToString(sum[:]) || len(got) != 43 {
		t.Errorf("MediaID = %q", got)
	}
}
