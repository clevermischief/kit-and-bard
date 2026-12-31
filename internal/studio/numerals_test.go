package studio

import (
	"log/slog"
	"strconv"
	"testing"
	"time"

	"kitandbard/internal/builder"
)

func TestChaptersWithoutAnIconShowTheirNumber(t *testing.T) {
	y, store := &fakeYoto{}, newFakeStore()
	s, err := New(Options{Store: store, Yoto: y, Now: time.Now, Logger: slog.New(slog.DiscardHandler), Poll: time.Millisecond, Wait: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	_ = store.ReplaceIconCatalog(t.Context(), time.Now(), CatalogYoto, []CatalogIcon{
		{Source: CatalogYoto, MediaID: "one", Title: "Number - 1"}, {Source: CatalogYoto, MediaID: "two", Title: "Numbers - 2"},
		{Source: CatalogYoto, MediaID: "moon", Title: "Moon"}, {Source: CatalogYoto, MediaID: "big", Title: "Numbers - 31"}})
	numerals, err := s.Numerals(t.Context())
	if err != nil || len(numerals) != MaxNumeral || numerals[0] != "yoto:#one" || numerals[1] != "yoto:#two" || numerals[2] != "" {
		t.Fatalf("%v %v", numerals, err)
	}
	items := []builder.Item{audioItem("A", 60), audioItem("B", 60), audioItem("C", 60)}
	items[1].Icon = "yoto:#mine"
	d, err := s.CreateDraft(t.Context(), builder.Draft{Title: "Numbers", Items: items})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish(t.Context(), d.ID, d.Revision); err != nil {
		t.Fatal(err)
	}
	ch := y.created[0].Content.Chapters
	if ch[0].Display.Icon16x16 != "yoto:#one" || ch[1].Display.Icon16x16 != "yoto:#mine" || ch[2].Display != nil {
		t.Fatalf("chapter icons: %+v %+v %+v", ch[0].Display, ch[1].Display, ch[2].Display)
	}
}

// A book that opens with credits and a prologue: the number pictures follow the labels, so
// Chapter 1 shows 1 although it is third on the card, and a chapter labelled with a letter
// has no number picture, which leaves the player to draw the letter.
func TestANumberPictureFollowsTheChaptersLabel(t *testing.T) {
	y, store := &fakeYoto{}, newFakeStore()
	s, err := New(Options{Store: store, Yoto: y, Now: time.Now, Logger: slog.New(slog.DiscardHandler), Poll: time.Millisecond, Wait: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	_ = store.ReplaceIconCatalog(t.Context(), time.Now(), CatalogYoto, []CatalogIcon{
		{Source: CatalogYoto, MediaID: "one", Title: "Number - 1"}, {Source: CatalogYoto, MediaID: "two", Title: "Number - 2"},
		{Source: CatalogYoto, MediaID: "three", Title: "Number - 3"}, {Source: CatalogYoto, MediaID: "five", Title: "Number - 5"},
		{Source: CatalogYoto, MediaID: "six", Title: "Number - 6"}})
	made := 0
	labelled := func(title, label string) builder.Item {
		made++
		it := audioItem(strconv.Itoa(made), 60) // the audio's name may not hold a space
		it.Title, it.Label = title, label
		return it
	}
	items := []builder.Item{
		labelled("Opening credits", "C"), labelled("Prologue", "P"), labelled("Chapter 1", "1"), labelled("Chapter 2", " 2 "),
		labelled("An interlude", ""), labelled("Chapter 3", "3"), labelled("Epilogue", "E"),
	}
	items[5].Icon = "yoto:#mine"
	d, err := s.CreateDraft(t.Context(), builder.Draft{Title: "A book", Items: items})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Publish(t.Context(), d.ID, d.Revision); err != nil {
		t.Fatal(err)
	}
	icon := func(ch int) string {
		if d := y.created[0].Content.Chapters[ch].Display; d != nil {
			return d.Icon16x16
		}
		return ""
	}
	want := []struct{ label, icon string }{
		{"C", ""}, {"P", ""}, {"1", "yoto:#one"}, {"2", "yoto:#two"},
		{"5", "yoto:#five"}, // no label: its place on the card, the fifth
		{"3", "yoto:#mine"}, // its own icon stays
		{"E", ""},
	}
	for i, w := range want {
		if got := y.created[0].Content.Chapters[i].OverlayLabel; got != w.label || icon(i) != w.icon {
			t.Errorf("chapter %d: label %q icon %q, want %q %q", i+1, got, icon(i), w.label, w.icon)
		}
	}
}

func TestWhichNumberAChapterShows(t *testing.T) {
	for _, c := range []struct {
		label string
		place int
		n     int
		ok    bool
	}{
		{"", 4, 4, true}, {"  ", 9, 9, true}, {"7", 1, 7, true}, {" 12 ", 1, 12, true}, {"07", 1, 7, true},
		{"0", 1, 0, false}, {"00", 1, 0, false}, {"P", 1, 0, false}, {"1a", 1, 0, false}, {"123", 1, 0, false},
		{"-1", 1, 0, false}, {"+1", 1, 0, false}, {"１", 1, 0, false}, {"1 2", 1, 0, false},
	} {
		if n, ok := numeralFor(c.label, c.place); ok != c.ok || (ok && n != c.n) {
			t.Errorf("numeralFor(%q, %d) = %d %v, want %d %v", c.label, c.place, n, ok, c.n, c.ok)
		}
	}
}
