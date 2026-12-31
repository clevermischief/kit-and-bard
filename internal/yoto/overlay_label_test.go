package yoto

import (
	"encoding/json"
	"net/http"
	"testing"
)

// These examples cover several chapter label formats, including an
// unlabelled introduction before "1", letters, a multi-track chapter whose tracks carry
// their own labels, a chapter labelled only through its single track, and none at all.
const labelledCard = `{"card":{"cardId":"CardA","title":"Story","content":{"chapters":[
 {"key":"intro","title":"Introduction","tracks":[{"key":"t0","title":"Introduction"}]},
 {"key":"one","overlayLabel":"1","title":"The Path","tracks":[{"key":"t1","overlayLabel":"1","title":"The Path"}]},
 {"key":"menu","overlayLabel":"0","title":"Menu","tracks":[{"key":"a","overlayLabel":"S"},{"key":"b","overlayLabel":"R"},{"key":"c"}]},
 {"key":"only-track","title":"Song","tracks":[{"key":"t2","overlayLabel":"5"}]},
 {"key":"bad","overlayLabel":" \u0007 ","tracks":[{"key":"t3","overlayLabel":"12345678901234567"}]}]}}}`

func TestPlayerLabelsComeFromTheCardNotItsOrder(t *testing.T) {
	c, _ := controlled(t, fastPolicy(), transportFunc(func(*http.Request) (*http.Response, error) { return answer(200, labelledCard), nil }))
	metadata, err := managedAPI(t, c, "one").CardTitle(t.Context(), "fake-access", "CardA")
	if err != nil {
		t.Fatal(err)
	}
	p := metadata.Presentation
	for _, want := range []struct{ chapter, track, label string }{
		{"intro", "t0", ""}, {"one", "t1", "1"}, {"one", "", "1"}, {"menu", "a", "S"}, {"menu", "b", "R"}, {"menu", "c", "0"},
		{"only-track", "t2", "5"}, {"only-track", "", "5"}, {"bad", "t3", ""}, {"missing", "", ""},
	} {
		if got := p.Label(want.chapter, want.track); got != want.label {
			t.Fatalf("label for %s/%s = %q, want %q", want.chapter, want.track, got, want.label)
		}
	}
	if (*CardPresentation)(nil).Label("one", "t1") != "" {
		t.Fatal("nil presentation produced a label")
	}
}

func TestCardDetailsCarryLabelsAndCanBeReadAgainFromAKeptBody(t *testing.T) {
	chapters, ok := DetailChaptersFromSource(json.RawMessage(labelledCard))
	if !ok || len(chapters) != 5 {
		t.Fatal("kept body not projected")
	}
	if chapters[0].Label != "" || chapters[1].Label != "1" || chapters[2].Label != "0" || chapters[2].Tracks[0].Label != "S" || chapters[3].Label != "5" || chapters[4].Label != "" {
		t.Fatalf("labels %+v", chapters)
	}
	if PlayedLabel(chapters[2], chapters[2].Tracks[2]) != "0" || PlayedLabel(chapters[2], chapters[2].Tracks[1]) != "R" {
		t.Fatal("track label should win, then its chapter's")
	}
	for _, body := range []string{"", "{}", `{"card":{}}`, `{"card":{"content":{}}}`, "not json"} {
		if _, ok := DetailChaptersFromSource(json.RawMessage(body)); ok {
			t.Fatalf("accepted %q", body)
		}
	}
}

func TestPlayerLabelKeepsShortPlainText(t *testing.T) {
	for in, want := range map[string]string{"1": "1", " 2 ": "2", "🐉": "🐉", "ABCDEFGHIJKL": "ABCDEFGHIJKL", "": "", "a\nb": "", "12345678901234567": "", "\xff": ""} {
		if got := PlayerLabel(in); got != want {
			t.Fatalf("PlayerLabel(%q) = %q, want %q", in, got, want)
		}
	}
}
