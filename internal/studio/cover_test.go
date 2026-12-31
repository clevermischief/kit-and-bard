package studio

import (
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"kitandbard/internal/builder"
)

func TestPublishGivesEveryNewCardACover(t *testing.T) {
	y := &fakeYoto{}
	s, err := New(Options{Store: newFakeStore(), Yoto: y, Now: time.Now, Logger: slog.New(slog.DiscardHandler),
		Poll: time.Millisecond, Wait: time.Second, Random: func(n int) int { return n - 1 }})
	if err != nil {
		t.Fatal(err)
	}
	var items []builder.Item // six of 55 minutes: two cards
	for _, title := range []string{"One", "Two", "Three", "Four", "Five", "Six"} {
		items = append(items, audioItem(title, 55*60))
	}
	for _, c := range []struct{ chosen, want string }{
		{"bee_green", "https://cdn.yoto.io/myo-cover/bee_green.gif"},
		{"", "https://cdn.yoto.io/myo-cover/unicorn_yellow.gif"}, // Random gave the last one
		{"random_mint", "https://cdn.yoto.io/myo-cover/unicorn_mint.gif"},
		{"bee_random", "https://cdn.yoto.io/myo-cover/bee_yellow.gif"},
		{"https://card-content.yotoplay.com/own1", "https://card-content.yotoplay.com/own1"}, // uploaded
	} {
		y.created = nil
		d, err := s.CreateDraft(t.Context(), builder.Draft{Title: "Book", Cover: c.chosen, Items: items})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Publish(t.Context(), d.ID, d.Revision); err != nil {
			t.Fatal(err)
		}
		if len(y.created) != 2 {
			t.Fatalf("%d cards", len(y.created))
		}
		for _, card := range y.created {
			if card.Metadata.Cover == nil || card.Metadata.Cover.ImageL != c.want {
				t.Fatalf("chosen %q: cover %+v, want %s on every part", c.chosen, card.Metadata.Cover, c.want)
			}
		}
	}
}

func TestPublishRefusesAnUnknownCover(t *testing.T) {
	y := &fakeYoto{}
	s, _ := newTestService(t, y)
	d, err := s.CreateDraft(t.Context(), builder.Draft{Title: "Book", Cover: "dog_blue", Items: []builder.Item{audioItem("One", 60)}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish(t.Context(), d.ID, d.Revision); err == nil || len(y.created) != 0 {
		t.Fatal("an unknown cover was published", err)
	}
}

func TestEditedCardChangesTheCoverOnlyWhenOneIsChosen(t *testing.T) {
	const custom = `{"card":{"cardId":"cardA","title":"T","metadata":{"cover":{"imageL":"https://card-content.yotoplay.com/x/pub/a","imageM":"m"},"media":{}},
 "content":{"chapters":[{"key":"01","title":"One","tracks":[{"key":"01","title":"One","type":"audio","format":"opus","trackUrl":"yoto:#abc","duration":10,"fileSize":5}]}]}}}`
	d := builder.Draft{Title: "T", Items: []builder.Item{{Title: "One", Chapter: "01", Kept: &builder.Kept{Tracks: 1, Seconds: 10, Bytes: 5}}}}
	cover := func(body []byte) map[string]any {
		var card struct {
			Metadata struct {
				Cover map[string]any `json:"cover"`
			} `json:"metadata"`
		}
		if err := json.Unmarshal(body, &card); err != nil {
			t.Fatal(err)
		}
		return card.Metadata.Cover
	}
	body, _, err := editedCard([]byte(custom), "cardA", d)
	if err != nil {
		t.Fatal(err)
	}
	if got := cover(body); got["imageL"] != "https://card-content.yotoplay.com/x/pub/a" || got["imageM"] != "m" {
		t.Fatalf("kept cover changed: %v", got)
	}
	d.Cover = "rocket_mint"
	if body, _, err = editedCard([]byte(custom), "cardA", d); err != nil {
		t.Fatal(err)
	}
	if got := cover(body); len(got) != 1 || got["imageL"] != "https://cdn.yoto.io/myo-cover/rocket_mint.gif" {
		t.Fatalf("chosen cover: %v", got)
	}
}
