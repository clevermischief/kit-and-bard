package streams

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPictureAcceptsPicturesUpToTheLimit(t *testing.T) {
	jpeg := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte{0}, 300<<10)...)
	mux := http.NewServeMux()
	mux.HandleFunc("/photo.jpg", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(jpeg) })
	mux.HandleFunc("/huge.jpg", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, make([]byte, MaxPictureBytes)...))
	})
	mux.HandleFunc("/old.bmp", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("BM\x00\x00\x00\x00\x00\x00\x00\x00"))
	})
	mux.HandleFunc("/page", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>not a picture</html>")) })
	server := httptest.NewServer(mux)
	defer server.Close()
	service := New(Options{Client: testClient(), Now: func() time.Time { return time.Unix(1800000000, 0) }})

	data, kind, err := service.Picture(t.Context(), server.URL+"/photo.jpg")
	if err != nil || kind != "image/jpeg" || !bytes.Equal(data, jpeg) {
		t.Fatalf("picture = %q, %d bytes, %v", kind, len(data), err)
	}
	if _, _, err := service.Icon(t.Context(), "studio", server.URL+"/photo.jpg"); !errors.Is(err, ErrIconUnavailable) {
		t.Fatal("an icon is still capped at 256 KiB:", err)
	}
	for path, want := range map[string]error{"/huge.jpg": ErrPictureTooLarge, "/old.bmp": ErrNotImage, "/page": ErrNotImage, "/gone": ErrIconUnavailable} {
		if _, _, err := service.Picture(t.Context(), server.URL+path); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", path, err, want)
		}
	}
}
