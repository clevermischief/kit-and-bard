package yoto

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

const streamCardBody = `{"card":{"cardId":"CardA","title":"Invented radio","futureField":{"kept":true},"content":{"chapters":[
	{"key":"c1","display":{"icon16x16":"yoto:#chapterIcon1"},"tracks":[
		{"key":"t1","type":"stream","format":"mp3","trackUrl":"https://radio.example/live?token=private","display":{"icon16x16":"yoto:#trackIcon01","iconUrl16x16":"https://icons.example/radio.png"}},
		{"key":"t2","type":"audio","trackUrl":"yoto:#abcdef","display":{"icon16x16":"yoto:#trackIcon02"}}]},
	{"key":"c2","tracks":[{"key":"t1","type":"stream","trackUrl":"http://192.168.1.20:8000/stream","display":{"iconUrl16x16":"http://nas.local/icon.png"}}]},
	{"key":"c3","display":{"iconUrl16x16":"javascript:alert(1)"},"tracks":[{"key":"t1","type":"stream","trackUrl":"file:///etc/passwd"}]}]}}}`

func TestCardDetailKeepsWholeSourceAndMarksWebIcons(t *testing.T) {
	c, _ := controlled(t, fastPolicy(), transportFunc(func(*http.Request) (*http.Response, error) { return answer(200, streamCardBody), nil }))
	detail, err := managedAPI(t, c, "one").CardDetail(t.Context(), "fake-access", "CardA")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(detail.Source, []byte(`"futureField"`)) || !bytes.Contains(detail.Source, []byte("token=private")) {
		t.Fatal("upstream body was not kept whole")
	}
	encoded, err := json.Marshal(detail)
	if err != nil || bytes.Contains(encoded, []byte("radio.example")) || bytes.Contains(encoded, []byte("icons.example")) || bytes.Contains(encoded, []byte("futureField")) {
		t.Fatalf("browser projection leaked source fields: %s", encoded)
	}
	track := detail.Chapters[0].Tracks[0]
	if track.Type != "stream" || track.Format != "mp3" || !track.WebIcon || detail.Chapters[0].Tracks[1].WebIcon {
		t.Fatalf("track projection = %+v", detail.Chapters[0].Tracks)
	}
	if !detail.Chapters[1].WebIcon || detail.Chapters[0].WebIcon || detail.Chapters[2].WebIcon {
		t.Fatal("chapter web icon fallback wrong")
	}
}

func TestParseCardSourcesKeepsWebAddressesOnly(t *testing.T) {
	sources, err := ParseCardSources(json.RawMessage(streamCardBody))
	if err != nil {
		t.Fatal(err)
	}
	if got := sources[[2]string{"c1", "t1"}]; !got.Stream || got.URL != "https://radio.example/live?token=private" || got.Format != "mp3" {
		t.Fatalf("stream source = %+v", got)
	}
	if sources[[2]string{"c1", "t2"}].Stream || sources[[2]string{"c3", "t1"}].URL != "" {
		t.Fatal("non-stream or non-web address kept")
	}
	if sources.IconURL("c1", "t1") != "https://icons.example/radio.png" || sources.IconURL("c1", "t2") != "" || sources.IconURL("c1", "") != "" {
		t.Fatal("track web icon must not leak to siblings or a chapter with its own icon")
	}
	if sources.IconURL("c2", "") != "http://nas.local/icon.png" || sources.IconURL("c3", "") != "" {
		t.Fatal("chapter fallback or unsafe icon handling wrong")
	}
}

func TestPresentationWebIconWinsOnEachItem(t *testing.T) {
	c, _ := controlled(t, fastPolicy(), transportFunc(func(*http.Request) (*http.Response, error) { return answer(200, streamCardBody), nil }))
	metadata, err := managedAPI(t, c, "one").CardTitle(t.Context(), "fake-access", "CardA")
	if err != nil {
		t.Fatal(err)
	}
	p := metadata.Presentation
	if icon, web := p.IconSource("c1", "t1"); !web || icon != "" {
		t.Fatal("web icon did not win over the track's pixel icon")
	}
	if icon, web := p.IconSource("c1", "t2"); web || icon != "https://media-secure-v2.api.yotoplay.com/icons/trackIcon02" {
		t.Fatal("pixel icon track changed", icon, web)
	}
	if _, web := p.IconSource("c2", "t1"); !web {
		t.Fatal("home-network web icon not marked")
	}
	if !p.Stream("c1", "t1") || p.Stream("c1", "t2") || !p.Stream("c2", "t1") {
		t.Fatal("stream marks wrong", p.Streams)
	}
}

// An uploaded track's reference is Yoto's own hash, 43 characters of base64url, not hex.
func TestParseCardSourcesKeepsAnUploadedTracksReference(t *testing.T) {
	raw := json.RawMessage(`{"card":{"content":{"chapters":[{"key":"01","tracks":[{"key":"01","type":"audio","trackUrl":"yoto:#TbpEx4JGUdmM9KAEN5b3Mh_ek5oXJtXkQzHtNllB-CY"}]},
		{"key":"02","tracks":[{"key":"01","type":"audio","trackUrl":"https://example.test/a.mp3"},{"key":"02","type":"audio","trackUrl":"yoto:#bad hash"}]}]}}}`)
	sources, err := ParseCardSources(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got := sources[[2]string{"01", "01"}].Audio; got != "TbpEx4JGUdmM9KAEN5b3Mh_ek5oXJtXkQzHtNllB-CY" {
		t.Fatal(got)
	}
	if sources[[2]string{"02", "01"}].Audio != "" || sources[[2]string{"02", "02"}].Audio != "" {
		t.Fatal("something other than a Yoto reference was read as one")
	}
	if !ValidAudioHash("4FnaOzqx_-0") || ValidAudioHash("") || ValidAudioHash("a/b") || ValidAudioHash(strings.Repeat("a", 129)) {
		t.Fatal("ValidAudioHash")
	}
}
