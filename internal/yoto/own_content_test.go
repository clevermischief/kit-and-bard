package yoto

import (
	"net/http"
	"strings"
	"testing"
)

func TestOwnCardsAndContent(t *testing.T) {
	c, _ := controlled(t, fastPolicy(), transportFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/content/mine":
			return answer(200, `{"cards":[{"cardId":"CardA","title":" Bedtime ","updatedAt":"2026-10-20T12:30:00.000Z","metadata":{"cover":{"imageL":"https://card-content.yotoplay.com/cover.png"}}},{"cardId":"CardB","title":"No date","metadata":{"cover":{"imageL":"https://evil.example/x.png"}}}]}`), nil
		case "/content/CardA":
			return answer(200, `{"card":{"cardId":"CardA","title":"Bedtime","metadata":{"description":" Calm "},"content":{"chapters":[
				{"key":"01","title":"First","overlayLabel":"A","display":{"icon16x16":"yoto:#icon_chapter1","iconUrl16x16":"http://lab.home/moon.png"},"tracks":[{"key":"01","title":" One ","type":"audio","format":"opus","channels":"stereo","trackUrl":"yoto:#abc","duration":61.5,"fileSize":1000}]},
				{"key":"02","title":"Radio","tracks":[{"key":"01","title":"Radio","type":"stream","format":"mp3","trackUrl":"https://radio.example/live","display":{"icon16x16":"https://web.example/i.png"}}]}]}}}`), nil
		}
		t.Error("unexpected path", req.URL.Path)
		return answer(404, `{}`), nil
	}))
	api := managedAPI(t, c, "one")
	cards, err := api.OwnCards(t.Context(), "fake-access")
	if err != nil || len(cards) != 2 || cards[0].Title != "Bedtime" || cards[0].UpdatedAt.UnixMilli() != 1792499400000 || !cards[1].UpdatedAt.IsZero() ||
		cards[0].CoverURL != "https://card-content.yotoplay.com/cover.png" || cards[1].CoverURL != "" {
		t.Fatal("own card list", cards, err)
	}
	body, err := api.OwnCardContent(t.Context(), "fake-access", "CardA")
	if err != nil || len(body.Tracks) != 2 || body.Description != "Calm" || body.Podcast || len(body.Source) == 0 {
		t.Fatal("own card content", body, err)
	}
	assertOwnTracks(t, body.Tracks[0], body.Tracks[1])
}

func assertOwnTracks(t *testing.T, one, radio OwnTrack) {
	t.Helper()
	if one.TrackURL != "yoto:#abc" || one.Title != "One" || one.FileSize != 1000 || one.Label != "A" || one.ChapterTitle != "First" ||
		one.Icon != "yoto:#icon_chapter1" || one.IconURL != "https://media-secure-v2.api.yotoplay.com/icons/icon_chapter1" ||
		one.WebIcon != "http://lab.home/moon.png" {
		t.Fatalf("audio track %+v", one)
	}
	if radio.Type != "stream" || radio.Chapter != 1 || radio.ChapterKey != "02" || radio.Icon != "" || radio.WebIcon != "" {
		t.Fatalf("stream track %+v", radio)
	}
}

func TestOwnCardContentFlagsPodcasts(t *testing.T) {
	for _, card := range []string{`{"metadata":{"category":"podcast"}}`, `{"metadata":{"feedUrl":"https://feed.example/rss"}}`, `{"content":{"editSettings":{"podcastType":"managed"}}}`} {
		reply := `{"card":` + strings.Replace(card, "{", `{"cardId":"CardA","title":"Pod",`, 1) + `}`
		c, _ := controlled(t, fastPolicy(), transportFunc(func(*http.Request) (*http.Response, error) { return answer(200, reply), nil }))
		if body, err := managedAPI(t, c, "one").OwnCardContent(t.Context(), "fake-access", "CardA"); err != nil || !body.Podcast {
			t.Fatal("podcast not flagged", card, err)
		}
	}
}

func TestPlayableTracks(t *testing.T) {
	c, _ := controlled(t, fastPolicy(), transportFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path != "/content/CardA" || req.URL.Query().Get("playable") != "true" {
			t.Error("not a playable read", req.URL)
		}
		return answer(200, `{"card":{"content":{"chapters":[{"key":"01","tracks":[{"key":"01","trackUrl":"https://media.example/a?X-Amz-Signature=x"},{"key":"02","trackUrl":"yoto:#left"}]}]}}}`), nil
	}))
	urls, err := managedAPI(t, c, "one").PlayableTracks(t.Context(), "fake-access", "CardA")
	if err != nil || len(urls) != 1 || urls[[2]string{"01", "01"}] == "" {
		t.Fatal(urls, err)
	}
}

func TestOwnCardsRejectsMalformedLists(t *testing.T) {
	for _, reply := range []string{`{}`, `{"cards":null}`, `{"cards":[{"cardId":"../x"}]}`} {
		c, _ := controlled(t, fastPolicy(), transportFunc(func(*http.Request) (*http.Response, error) { return answer(200, reply), nil }))
		if _, err := managedAPI(t, c, "one").OwnCards(t.Context(), "fake-access"); err == nil {
			t.Fatal("accepted", reply)
		}
	}
	c, _ := controlled(t, fastPolicy(), transportFunc(func(*http.Request) (*http.Response, error) {
		return answer(200, `{"card":{"cardId":"Other","title":"x"}}`), nil
	}))
	if _, err := managedAPI(t, c, "one").OwnCardContent(t.Context(), "fake-access", "CardA"); err == nil {
		t.Fatal("accepted another card's body")
	}
}
