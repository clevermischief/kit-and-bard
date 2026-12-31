package reviewvideo

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

type fakeArt struct{}

func (fakeArt) CachedCover(_ context.Context, _ string, tile bool) ([]byte, string, error) {
	if tile {
		return []byte("tile"), "image/webp", nil
	}
	return []byte("original"), "image/png", nil
}

func testJob() Job {
	c := Card{ID: "first", Title: "An invented title", Milliseconds: 60000, Days: 1, Art: strings.Repeat("a", 64) + "/tile1"}
	return Job{Shape: "post", Width: 720, Period: "December", Locale: "en", Total: 10, Days: 2, Cards: tenCards(c)}
}
func tenCards(c Card) []Card {
	cards := make([]Card, 10)
	for i := range cards {
		cards[i] = c
	}
	return cards
}

func TestJobValid(t *testing.T) {
	job := testJob()
	if !job.Valid() {
		t.Fatal("valid job refused")
	}
	job.Cards[1].Art = "unregistered"
	if job.Valid() {
		t.Fatal("invalid art key accepted")
	}
	job.Cards[1].Art = ""
	job.Width = 1440
	if job.Valid() {
		t.Fatal("unexpected output width")
	}
}

func TestWorkerAcceptsOnlyTheSelectedArtwork(t *testing.T) {
	job := testJob()
	job.Cards[1].Art = ""
	h, err := (&Worker{art: fakeArt{}, web: fstest.MapFS{}}).serveJob(t.Context(), job)
	if err != nil {
		t.Fatal(err)
	}
	defer h.close()
	page, err := url.Parse(h.page)
	if err != nil {
		t.Fatal(err)
	}
	origin := "http://" + page.Host
	base := "/job/" + page.Fragment
	client := &http.Client{Timeout: 2 * time.Second}
	for _, tc := range []struct {
		path   string
		status int
		body   string
	}{{base + "/art/0", 200, "tile"}, {base + "/art/1", 404, ""}, {base + "/art/20", 404, ""}, {"/job/other/art/0", 404, ""}} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, origin+tc.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if err != nil || res.StatusCode != tc.status || (tc.body != "" && string(b) != tc.body) {
			t.Fatalf("art response %d", res.StatusCode)
		}
	}
	checkResult(t, h, client, origin, base)
}

func checkResult(t *testing.T, h *jobHost, client *http.Client, origin, base string) {
	t.Helper()
	mp4 := []byte("\x00\x00\x00\x18ftypisom")
	for _, from := range []string{"http://example.invalid", origin} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, origin+base+"/result", bytes.NewReader(mp4))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", from)
		req.Header.Set("Content-Type", "video/mp4")
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if from != origin && res.StatusCode != 403 {
			t.Fatal("foreign result accepted")
		}
	}
	select {
	case result := <-h.result:
		if !bytes.Equal(result, mp4) {
			t.Fatal("lost file")
		}
	default:
		t.Fatal("missing result")
	}
}
