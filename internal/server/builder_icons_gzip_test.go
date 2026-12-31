package server

import (
	"compress/gzip"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRevalidatedJSONGzipsWhenAccepted(t *testing.T) {
	value := map[string]string{"icons": strings.Repeat("moon ", 1000)}
	plain := httptest.NewRecorder()
	replyRevalidatedJSON(plain, httptest.NewRequestWithContext(t.Context(), "GET", "/", nil), value)
	r := httptest.NewRequestWithContext(t.Context(), "GET", "/", nil)
	r.Header.Set("Accept-Encoding", "gzip, br")
	zipped := httptest.NewRecorder()
	replyRevalidatedJSON(zipped, r, value)
	if zipped.Header().Get("Content-Encoding") != "gzip" || plain.Header().Get("Content-Encoding") != "" {
		t.Fatalf("encodings %q %q", zipped.Header().Get("Content-Encoding"), plain.Header().Get("Content-Encoding"))
	}
	if zipped.Header().Get("ETag") != plain.Header().Get("ETag") || zipped.Body.Len() >= plain.Body.Len() {
		t.Fatal("same answer, same ETag, smaller body expected")
	}
	reader, err := gzip.NewReader(zipped.Body)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(reader)
	if err != nil || string(body) != plain.Body.String() {
		t.Fatal("gzipped body differs")
	}
}
