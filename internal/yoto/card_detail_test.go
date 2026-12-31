package yoto

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestCardDetailProjectsChaptersIconsAndWhitelistedMetadata(t *testing.T) {
	body := `{"card":{"cardId":"CardA","title":"Forest","createdAt":"2026-01-02T00:00:00Z","creatorEmail":"private-owner","shareLinkUrl":"private-share","metadata":{"description":"A forest story","authors":["Author One","Author Two"],"abridged":false,"minAge":0,"media":{"fileSize":1048576,"format":"mp3","audioUrl":"private-audio"},"status":{"name":"live","secret":"private-status"}},"content":{"config":{"shuffle":false},"chapters":[{"key":"opaque-chapter","title":"123456789","display":{"icon16x16":"yoto:#abcdefgh1234"},"tracks":[{"key":"opaque-track","title":"A real title","duration":0,"trackUrl":"private-track"}]},{"key":"another","title":"Songs","tracks":[{"key":"one","duration":30},{"key":"two","duration":40}]}]}}}`
	c, _ := controlled(t, fastPolicy(), transportFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path != "/card/CardA" {
			t.Error("wrong metadata route")
		}
		return answer(200, body), nil
	}))
	detail, err := managedAPI(t, c, "one").CardDetail(t.Context(), "fake-access", "CardA")
	if err != nil || !detail.ContentsAvailable || len(detail.Chapters) != 2 {
		t.Fatal("details failed", err)
	}
	assertDetailChapter(t, detail)
	values := map[string]string{}
	for _, field := range detail.Metadata {
		values[field.Key] = field.Value
	}
	if values["abridged"] != "false" || values["minAge"] != "0" || values["status"] != "live" || values["shuffle"] != "false" {
		t.Fatal("false/zero metadata lost", values)
	}
	raw, err := json.Marshal(detail)
	if err != nil || strings.Contains(string(raw), "private-") {
		t.Fatal("private upstream metadata escaped")
	}
}

func assertDetailChapter(t *testing.T, detail CardDetail) {
	t.Helper()
	chapter := detail.Chapters[0]
	if chapter.Title != "A real title" || chapter.Key != "opaque-chapter" || chapter.Tracks[0].Key != "opaque-track" || chapter.IconURL != "https://media-secure-v2.api.yotoplay.com/icons/abcdefgh1234" || chapter.Duration == nil || *chapter.Duration != 0 || *detail.Chapters[1].Duration != 70 {
		t.Fatal("chapter projection incorrect")
	}
}

func TestCardDetailPreservesUnknownAndRejectsUnsafeKeysAndIcons(t *testing.T) {
	for _, body := range []string{`{"card":{"title":"Forest"}}`, `{"card":{"title":"Forest","content":{"chapters":[{"key":"chapter","display":{"icon16x16":"https://evil.test/icon"},"tracks":[{"key":"bad\nkey","duration":-1}]}]}}}`} {
		c, _ := controlled(t, fastPolicy(), transportFunc(func(*http.Request) (*http.Response, error) { return answer(200, body), nil }))
		detail, err := managedAPI(t, c, "one").CardDetail(t.Context(), "fake-access", "CardA")
		if err != nil {
			t.Fatal(err)
		}
		if len(detail.Chapters) > 0 && (detail.Chapters[0].Duration != nil || detail.Chapters[0].IconURL != "" || detail.Chapters[0].Tracks[0].Key != "") {
			t.Fatal("invented duration or accepted unsafe selection")
		}
	}
	for _, body := range []string{`{}`, `{"card":{"cardId":"Other","title":"Forest"}}`, `{"card":{"title":""}}`} {
		c, _ := controlled(t, fastPolicy(), transportFunc(func(*http.Request) (*http.Response, error) { return answer(200, body), nil }))
		if _, err := managedAPI(t, c, "one").CardDetail(t.Context(), "fake-access", "CardA"); err == nil {
			t.Fatal("invalid card accepted")
		}
	}
}
