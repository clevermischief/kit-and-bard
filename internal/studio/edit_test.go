package studio

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"kitandbard/internal/builder"
	"kitandbard/internal/yoto"
)

// sourceCard is a card as GET /content/{id} returns it, with fields the builder never sets.
const sourceCard = `{"card":{"cardId":"cardA","title":"Bedtime","userId":"u1","createdAt":"2026-01-01T00:00:00Z","updatedAt":"2026-10-20T12:30:00.000Z",
 "metadata":{"description":"Old","author":"Mum","media":{"duration":200,"fileSize":3000}},
 "content":{"config":{"resumeTimeout":2592000,"autoadvance":"next"},"playbackType":"linear","version":"1","chapters":[
  {"key":"01","title":"One","overlayLabel":"1","display":{"icon16x16":"yoto:#iconOne"},"ambient":{"defaultTrackAmbient":"x"},
   "tracks":[{"key":"01","title":"One","type":"audio","format":"opus","trackUrl":"yoto:#aaa","duration":60,"fileSize":1000,"events":{"onEnd":"stop"},"display":{"icon16x16":"yoto:#iconOne"}}]},
  {"key":"02","title":"Two parts","overlayLabel":"B","tracks":[
   {"key":"01","title":"Part 1","type":"audio","format":"opus","trackUrl":"yoto:#bbb","duration":70,"fileSize":1000},
   {"key":"02","title":"Part 2","type":"audio","format":"opus","trackUrl":"yoto:#ccc","duration":70.5,"fileSize":1000}]}]}}}`

func ownBody(t *testing.T, updated time.Time) yoto.OwnCardBody {
	t.Helper()
	return yoto.OwnCardBody{ID: "cardA", Title: "Bedtime", Description: "Old", UpdatedAt: updated, Source: json.RawMessage(sourceCard), Tracks: []yoto.OwnTrack{
		{Chapter: 0, ChapterKey: "01", ChapterTitle: "One", Label: "1", TrackKey: "01", Title: "One", Type: "audio", Format: "opus", TrackURL: "yoto:#aaa", Duration: 60, FileSize: 1000, Icon: "yoto:#iconOne"},
		{Chapter: 1, ChapterKey: "02", ChapterTitle: "Two parts", Label: "B", TrackKey: "01", Title: "Part 1", Type: "audio", Format: "opus", TrackURL: "yoto:#bbb", Duration: 70, FileSize: 1000},
		{Chapter: 1, ChapterKey: "02", ChapterTitle: "Two parts", Label: "B", TrackKey: "02", Title: "Part 2", Type: "audio", Format: "opus", TrackURL: "yoto:#ccc", Duration: 70.5, FileSize: 1000},
	}}
}

func TestDraftFromCardKeepsChaptersAndLabels(t *testing.T) {
	d, err := draftFromCard(ownBody(t, time.Time{}))
	if err != nil || d.Title != "Bedtime" || d.Description != "Old" || len(d.Items) != 2 {
		t.Fatal(d, err)
	}
	assertOpenedItems(t, d.Items[0], d.Items[1])
	if p := builder.Validate(d, builder.DefaultLimits()); len(p) != 0 {
		t.Fatal("an opened card must be valid as it is", p)
	}
}

func assertOpenedItems(t *testing.T, one, two builder.Item) {
	t.Helper()
	if one.Chapter != "01" || one.Track != "01" || one.Label != "" || one.Audio == nil || one.Icon != "yoto:#iconOne" || one.Kept != nil {
		t.Fatalf("single-track chapter %+v", one)
	}
	assertOpenedTracks(t, two)
}

func assertOpenedTracks(t *testing.T, two builder.Item) {
	t.Helper()
	if two.Chapter != "02" || two.Label != "B" || two.Audio != nil || two.Kept != nil || len(two.Tracks) != 2 || two.Seconds() != 140.5 {
		t.Fatalf("chapter of two tracks %+v", two)
	}
	if part := two.Tracks[1]; part.Key != "02" || part.Title != "Part 2" || part.Kept == nil || part.Kept.Seconds != 70.5 || part.Audio != nil {
		t.Fatalf("its second track %+v", part)
	}
}

func TestEditedCardChangesOnlyWhatTheDraftEdits(t *testing.T) {
	d, _ := draftFromCard(ownBody(t, time.Time{}))
	d.Title, d.Description = "Bedtime stories", ""
	kept, one := d.Items[1], d.Items[0]
	one.Title, one.Icon = "First", "yoto:#iconNew"
	added := builder.Item{Title: "Radio", Stream: &builder.Stream{URL: "https://radio.example/live"}}
	d.Items = []builder.Item{kept, one, added} // moved, renamed and a new chapter
	body, totals, err := editedCard([]byte(sourceCard), "cardA", d)
	if err != nil || totals.tracks != 4 || totals.seconds != 200.5 || totals.bytes != 3000 {
		t.Fatal(totals, err)
	}
	text := string(body)
	for _, keep := range []string{`"autoadvance":"next"`, `"author":"Mum"`, `"defaultTrackAmbient":"x"`, `"onEnd":"stop"`, `"duration":70.5`} {
		if !strings.Contains(text, keep) {
			t.Errorf("lost %s: %s", keep, text)
		}
	}
	for _, gone := range []string{`"userId"`, `"createdAt"`, `"updatedAt"`, `"description"`} {
		if strings.Contains(text, gone) {
			t.Errorf("still sends %s: %s", gone, text)
		}
	}
	assertEditedChapters(t, body)
}

func assertEditedChapters(t *testing.T, body []byte) {
	t.Helper()
	var card struct {
		CardID, Title string
		Content       struct{ Chapters []yoto.Chapter }
	}
	if err := json.Unmarshal(body, &card); err != nil || card.CardID != "cardA" || card.Title != "Bedtime stories" || len(card.Content.Chapters) != 3 {
		t.Fatalf("%+v %v", card, err)
	}
	assertChapterEdits(t, card.Content.Chapters)
}

func assertChapterEdits(t *testing.T, ch []yoto.Chapter) {
	t.Helper()
	if ch[0].Key != "02" || ch[0].OverlayLabel != "B" || len(ch[0].Tracks) != 2 || ch[0].Tracks[1].Title != "Part 2" {
		t.Fatalf("kept chapter %+v", ch[0])
	}
	if ch[1].Key != "01" || ch[1].Title != "First" || ch[1].OverlayLabel != "2" || ch[1].Tracks[0].Title != "First" ||
		ch[1].Display.Icon16x16 != "yoto:#iconNew" || ch[1].Tracks[0].Display.Icon16x16 != "yoto:#iconNew" || ch[1].Tracks[0].TrackURL != "yoto:#aaa" {
		t.Fatalf("edited chapter %+v", ch[1])
	}
	if ch[2].Key != "03" || ch[2].Tracks[0].Type != "stream" || ch[2].Tracks[0].Duration != 0 {
		t.Fatalf("new chapter %+v", ch[2])
	}
}

func TestEditedCardRefusesChaptersNotOnTheCard(t *testing.T) {
	d := builder.Draft{Title: "x", Items: []builder.Item{{Title: "x", Chapter: "09", Kept: &builder.Kept{Tracks: 1}}}}
	if _, _, err := editedCard([]byte(sourceCard), "cardA", d); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	d.Items = []builder.Item{{Title: "a", Chapter: "02", Kept: &builder.Kept{}}, {Title: "b", Chapter: "02", Kept: &builder.Kept{}}}
	if _, _, err := editedCard([]byte(sourceCard), "cardA", d); !errors.Is(err, ErrInvalid) {
		t.Fatal("one chapter placed twice", err)
	}
}

type fakeWriter struct {
	y      *fakeYoto
	bodies [][]byte
	err    error
}

func (f *fakeWriter) SaveCardBody(_ context.Context, body []byte) (string, error) {
	f.bodies = append(f.bodies, body)
	if f.y != nil && f.err == nil {
		c := f.y.bodies["cardA"]
		c.Source = append(append([]byte(`{"card":`), body...), '}')
		f.y.bodies["cardA"] = c
	}
	return "cardA", f.err
}

func editService(t *testing.T, updated time.Time) (*Service, *fakeStore, *fakeYoto, *fakeWriter) {
	t.Helper()
	y := &fakeYoto{bodies: map[string]yoto.OwnCardBody{"cardA": ownBody(t, updated)}}
	s, store := newTestService(t, y)
	y.own = []yoto.OwnCard{{ID: "cardA"}}
	w := &fakeWriter{y: y}
	s.opts.Writer = w
	store.indexed["cardA"] = updated
	return s, store, y, w
}

func TestEditCardSavesWithUndoAndClosesTheDraft(t *testing.T) {
	opened := time.UnixMilli(1792499400000)
	s, store, _, w := editService(t, opened)
	if _, err := s.EditCard(t.Context(), "shared"); !errors.Is(err, ErrNotFound) {
		t.Fatal("a card not in the household's library", err)
	}
	d, err := s.EditCard(t.Context(), "cardA")
	if err != nil || d.Body.Edit == nil || d.Body.Edit.UpdatedAt != opened.UnixMilli() {
		t.Fatal(d, err)
	}
	if again, _ := s.EditCard(t.Context(), "cardA"); again.ID != d.ID {
		t.Fatal("a second draft for the same card")
	}
	d.Body.Title = "Renamed"
	d, _ = store.UpdateDraft(t.Context(), time.Now(), d)
	out, err := s.Publish(t.Context(), d.ID, d.Revision)
	if err != nil || !out.Finished || len(w.bodies) != 1 || !strings.Contains(string(w.bodies[0]), `"title":"Renamed"`) {
		t.Fatal(out, err)
	}
	if _, ok := store.drafts[d.ID]; ok || len(store.versions) != 2 || store.versions[0].card != "cardA" {
		t.Fatal("draft kept or no undo copy", store.versions)
	}
	assertUndo(t, s, w)
}

func assertUndo(t *testing.T, s *Service, w *fakeWriter) {
	t.Helper()
	if err := s.UndoUpdate(t.Context(), "cardA"); err != nil || len(w.bodies) != 2 || strings.Contains(string(w.bodies[1]), `"userId"`) ||
		!strings.Contains(string(w.bodies[1]), `"title":"Bedtime"`) {
		t.Fatal("undo", err)
	}
	if err := s.UndoUpdate(t.Context(), "cardA"); err != nil || !strings.Contains(string(w.bodies[2]), "Renamed") {
		t.Fatal("restore itself is reversible", err)
	}
}

func TestEditRefusesACardChangedInTheYotoApp(t *testing.T) {
	s, store, y, w := editService(t, time.UnixMilli(1000))
	d, _ := s.EditCard(t.Context(), "cardA")
	remote := ownBody(t, time.UnixMilli(2000))
	remote.Source = []byte(strings.Replace(string(remote.Source), "Bedtime", "External", 1))
	y.bodies["cardA"] = remote // edited in the Yoto app meanwhile
	if _, err := s.Publish(t.Context(), d.ID, d.Revision); !errors.Is(err, ErrCardChanged) || len(w.bodies) != 0 || len(store.versions) != 2 {
		t.Fatal(err)
	}
}

func TestEditStaysOneCard(t *testing.T) {
	s, store, _, w := editService(t, time.Time{})
	d, _ := s.EditCard(t.Context(), "cardA")
	for i := range 99 { // 2 + 99 new chapters makes 102 tracks
		d.Body.Items = append(d.Body.Items, builder.Item{Title: "x" + string(rune('a'+i%26)), Stream: &builder.Stream{URL: "https://radio.example/live"}})
	}
	d, _ = store.UpdateDraft(t.Context(), time.Now(), d)
	var problems builder.Problems
	if _, err := s.Publish(t.Context(), d.ID, d.Revision); !errors.As(err, &problems) || problems[0].Code != builder.CodeCardFull || len(w.bodies) != 0 {
		t.Fatal(err)
	}
}

func TestEditedCardSetsAndClearsWebIcon(t *testing.T) {
	d, _ := draftFromCard(ownBody(t, time.Time{}))
	d.Items[0].WebIcon = "http://lab.home/moon.png"
	body, _, err := editedCard([]byte(sourceCard), "cardA", d)
	if err != nil {
		t.Fatal(err)
	}
	one := webIconChapter(t, body)
	if one.Display.IconURL16x16 != "http://lab.home/moon.png" || one.Tracks[0].Display.IconURL16x16 != "http://lab.home/moon.png" ||
		one.Tracks[0].Display.Icon16x16 != "yoto:#iconOne" {
		t.Fatalf("set %+v %+v", one.Display, one.Tracks[0].Display)
	}
	d.Items[0].WebIcon = ""
	body, _, err = editedCard([]byte(`{"card":`+string(body)+`}`), "cardA", d)
	if err != nil {
		t.Fatal(err)
	}
	one = webIconChapter(t, body)
	if one.Display.IconURL16x16 != "" || one.Tracks[0].Display.IconURL16x16 != "" || one.Tracks[0].Display.Icon16x16 != "yoto:#iconOne" {
		t.Fatalf("cleared %+v %+v: the static icon stays", one.Display, one.Tracks[0].Display)
	}
}

func webIconChapter(t *testing.T, body []byte) yoto.Chapter {
	t.Helper()
	var card struct {
		Content struct{ Chapters []yoto.Chapter }
	}
	if err := json.Unmarshal(body, &card); err != nil || len(card.Content.Chapters) == 0 || card.Content.Chapters[0].Display == nil ||
		card.Content.Chapters[0].Tracks[0].Display == nil {
		t.Fatalf("%s %v", body, err)
	}
	return card.Content.Chapters[0]
}
