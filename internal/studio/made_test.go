package studio

import (
	"strings"
	"testing"
	"time"

	"kitandbard/internal/builder"
)

// A card opened again says what Studio made a chapter's audio from: the draft that said so
// went when the card was made, the record under Yoto's reference did not. Known answer:
// chapter "01" of the card is the audio "aaa", made from 53:20 to 1:46:40 of Our Book.m4a
// a quarter faster; the other chapter has two tracks and is left as it is.
func TestACardOpenedAgainSaysWhatItsAudioWasMadeFrom(t *testing.T) {
	s, store, _, w := editService(t, time.UnixMilli(1792499400000))
	made := Made{Audio: "aaa", Source: strings.Repeat("f", 64), Media: 7, Name: "Our Book.m4a", Start: 3200, End: 6400, Tempo: 125, MadeAt: time.UnixMilli(1)}
	if err := store.SaveMade(t.Context(), made); err != nil {
		t.Fatal(err)
	}
	// Audio on the card that Studio did not make has no record, whatever else is kept.
	if err := store.SaveMade(t.Context(), Made{Audio: "zzz", Source: strings.Repeat("e", 64), Name: "Other.mp3", End: 9, Tempo: 100}); err != nil {
		t.Fatal(err)
	}
	d, err := s.EditCard(t.Context(), "cardA")
	if err != nil || len(d.Body.Items) != 2 {
		t.Fatal(d, err)
	}
	one, two := d.Body.Items[0], d.Body.Items[1]
	want := builder.Copy{Piece: "made", Layout: "parts", Seconds: 60, Media: 7, Name: "Our Book.m4a", From: 3200, To: 6400, Tempo: 125}
	if one.Chapter != "01" || one.Audio == nil || one.Copy == nil || *one.Copy != want {
		t.Fatalf("chapter one says %+v, want %+v", one.Copy, want)
	}
	if two.Copy != nil || len(two.Tracks) != 2 || two.Tracks[0].Copy != nil {
		t.Fatalf("a chapter of two tracks was marked: %+v", two)
	}
	savesAsBefore(t, s, w, d)
}

// savesAsBefore fails unless a marked card saves as it did: the record is only said, never
// sent, and the audio stays the card's.
func savesAsBefore(t *testing.T, s *Service, w *fakeWriter, d Draft) {
	t.Helper()
	body := d.Body.Draft
	body.Title = "Renamed"
	d, err := s.UpdateDraft(t.Context(), d.ID, d.Revision, body)
	if err != nil {
		t.Fatal("a marked chapter was refused:", err)
	}
	out, err := s.Publish(t.Context(), d.ID, d.Revision)
	if err != nil || !out.Finished || len(w.bodies) != 1 || !strings.Contains(string(w.bodies[0]), `"trackUrl":"yoto:#aaa"`) ||
		strings.Contains(string(w.bodies[0]), "Our Book") {
		t.Fatal(out, err, string(w.bodies[0]))
	}
}

// Audio left as recorded says so by leaving the speed out, and a file since deleted from
// Studio files is still named: what the audio was made from stays true.
func TestWhatAudioWasMadeFromOutlivesItsFile(t *testing.T) {
	gone := madeCopy(Made{Audio: "aaa", Name: "Long walk.wav", Start: 0, End: 1830, Tempo: 100}, 1830)
	want := builder.Copy{Piece: "made", Layout: "parts", Seconds: 1830, Name: "Long walk.wav", To: 1830}
	if *gone != want {
		t.Fatalf("%+v, want %+v", *gone, want)
	}
	if !boundedCopy(gone) {
		t.Fatal("a record whose file is gone was refused")
	}
	// A chapter that already says where its audio is from keeps its own record.
	s, store := newTestService(t, &fakeYoto{})
	if err := store.SaveMade(t.Context(), Made{Audio: "aaa", Name: "Other.mp3", End: 9, Tempo: 110}); err != nil {
		t.Fatal(err)
	}
	own := &builder.Copy{Job: "job", Service: 1, Item: "item-17", Piece: "pc-1", Layout: "parts", Seconds: 60}
	d := builder.Draft{Items: []builder.Item{
		{Title: "From a service", Audio: &builder.AudioRef{SHA256: "aaa", Duration: 60}, Copy: own},
		{Title: "A stream", Stream: &builder.Stream{URL: "https://radio.example/live"}},
		{Title: "Not made here", Audio: &builder.AudioRef{SHA256: "bbb", Duration: 60}},
	}}
	s.markMade(t.Context(), &d)
	if d.Items[0].Copy != own || d.Items[1].Copy != nil || d.Items[2].Copy != nil {
		t.Fatalf("%+v", d.Items)
	}
}
