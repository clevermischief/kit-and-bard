package storage

import (
	"reflect"
	"testing"
	"time"

	"kitandbard/internal/builder"
	"kitandbard/internal/media"
	"kitandbard/internal/modules"
	"kitandbard/internal/studio"
)

// Where copied pieces came from: found again by tag for reuse and by reference for
// listening reports, and gone with their connection.
func TestCopiedPiecesAreKeptWithTheirConnection(t *testing.T) {
	t.Parallel()
	s := openStudioRuntime(t, t.TempDir(), modules.Studio).Studio
	ctx := t.Context()
	id, err := s.CreateConnectedService(ctx, serviceRow("Shelf"))
	if err != nil {
		t.Fatal(err)
	}
	copied := studio.Copied{Service: id, Item: "item-17", Piece: "pc-3", ETag: `"e3"`, Title: "Chapter 2", Parts: []int{3}, Start: 1811.6, End: 5411.6,
		Audio:    builder.AudioRef{SHA256: "TbpEx4JGUdmM9KAEN5b3Mh_ek5oXJtXkQzHtNllB-CY", Format: "mp3", Channels: "stereo", Duration: 3600.2, FileSize: 57600000, Loudnorm: true},
		CopiedAt: time.UnixMilli(1800000000000)}
	if err := s.SaveCopied(ctx, copied); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCopied(ctx, copied); err != nil { // the same piece again replaces its row
		t.Fatal(err)
	}
	got, ok, err := s.CopiedPiece(ctx, studio.CopyKey{Service: id, Item: "item-17", Piece: "pc-3", ETag: `"e3"`, Loudnorm: true})
	same(t, "by tag", err, []any{got, ok}, []any{copied, true})
	if _, ok, err := s.CopiedPiece(ctx, studio.CopyKey{Service: id, Item: "item-17", Piece: "pc-3", ETag: `"e4"`, Loudnorm: true}); ok || err != nil {
		t.Fatal("a changed tag found the old piece", err)
	}
	if _, ok, err := s.CopiedPiece(ctx, studio.CopyKey{Service: id, Item: "item-17", Piece: "pc-3", ETag: `"e3"`, Loudnorm: false}); ok || err != nil {
		t.Fatal("another loudness found the piece", err)
	}
	got, ok, err = s.CopiedByAudio(ctx, "TbpEx4JGUdmM9KAEN5b3Mh_ek5oXJtXkQzHtNllB-CY")
	same(t, "by reference", err, []any{got, ok}, []any{copied, true})
	list, err := s.CopiedOfTitle(ctx, id, "item-17")
	same(t, "of the title", err, list, []studio.Copied{copied})
	if err := s.DeleteConnectedService(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.CopiedByAudio(ctx, "TbpEx4JGUdmM9KAEN5b3Mh_ek5oXJtXkQzHtNllB-CY"); ok || err != nil {
		t.Fatal("a removed connection's pieces are kept", err)
	}
}

func same(t *testing.T, name string, err error, got, want any) {
	t.Helper()
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: %v\n got %+v\nwant %+v", name, err, got, want)
	}
}

// A played track's reference comes from Studio's own record of the card: the body it pushed
// when it made the card, then its index of own cards once read.
func TestCardTrackAudioReadsStudiosOwnCards(t *testing.T) {
	t.Parallel()
	s := openStudioRuntime(t, t.TempDir(), modules.Studio).Studio
	ctx, now := t.Context(), time.UnixMilli(1800000000000)
	pushed := `{"cardId":"44tyg","title":"Book","metadata":{"media":{}},"content":{"chapters":[{"key":"01","tracks":[{"key":"01","type":"audio","trackUrl":"yoto:#TbpEx4JGUdmM9KAEN5b3Mh_ek5oXJtXkQzHtNllB-CY"}]}]}}`
	if err := s.SaveCard(ctx, now, "44tyg", "Book", []byte(pushed)); err != nil {
		t.Fatal(err)
	}
	sha, ok, err := s.CardTrackAudio(ctx, "44tyg", "01", "01")
	same(t, "pushed body", err, []any{sha, ok}, []any{"TbpEx4JGUdmM9KAEN5b3Mh_ek5oXJtXkQzHtNllB-CY", true})
	if _, ok, err := s.CardTrackAudio(ctx, "44tyg", "02", "01"); ok || err != nil {
		t.Fatal("a track the card does not have", err)
	}
	if _, ok, err := s.CardTrackAudio(ctx, "other", "01", "01"); ok || err != nil {
		t.Fatal("a card Studio does not know", err)
	}
	indexed := studio.IndexedCard{ID: "44tyg", Title: "Book", UpdatedAt: now, Editable: true, Body: []byte(`{"card":{"content":{"chapters":[]}}}`),
		Tracks: []studio.LibraryTrack{{ChapterKey: "02", TrackKey: "01", Title: "Two", Audio: &builder.AudioRef{SHA256: "4FnaOzqx", Format: "mp3", Duration: 10}}}}
	if err := s.SaveIndexedCard(ctx, now, indexed); err != nil {
		t.Fatal(err)
	}
	sha, ok, err = s.CardTrackAudio(ctx, "44tyg", "02", "01")
	same(t, "indexed track", err, []any{sha, ok}, []any{"4FnaOzqx", true})
}

// What audio was made from: found by Yoto's reference, replaced when the same audio is
// made again, and still told when the kept file is deleted. Media is the file's row while a
// file with that content is kept as audio.
func TestWhatAudioWasMadeFromIsKeptByItsReference(t *testing.T) {
	t.Parallel()
	s := openStudioRuntime(t, t.TempDir(), modules.Studio).Studio
	ctx := t.Context()
	source := "5f" + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcd"
	// A picture with the same content, kept first, is not the audio file.
	if _, err := s.AddMedia(ctx, time.UnixMilli(1800000000000), media.Item{Kind: media.KindPicture, Name: "cover.png", ContentType: "image/png", Bytes: 9, SHA256: source}); err != nil {
		t.Fatal(err)
	}
	file, err := s.AddMedia(ctx, time.UnixMilli(1800000000000), media.Item{Kind: media.KindAudio, Name: "Our Book.m4a", ContentType: "audio/mp4", Bytes: 9, SHA256: source})
	if err != nil {
		t.Fatal(err)
	}
	made := studio.Made{Audio: "TbpEx4JGUdmM9KAEN5b3Mh_ek5oXJtXkQzHtNllB-CY", Source: source, Name: "Our Book.m4a", Start: 3200, End: 6412.5, Tempo: 125,
		MadeAt: time.UnixMilli(1800000000000)}
	if err := s.SaveMade(ctx, made); err != nil {
		t.Fatal(err)
	}
	want := made
	want.Media = file.ID
	got, ok, err := s.MadeByAudio(ctx, made.Audio)
	same(t, "by reference", err, []any{got, ok}, []any{want, true})
	if _, ok, err := s.MadeByAudio(ctx, "another-reference"); ok || err != nil {
		t.Fatal("audio Studio did not make has a record", err)
	}
	made.Tempo, made.MadeAt = 110, time.UnixMilli(1800000001000) // made again: one row, the newer
	if err := s.SaveMade(ctx, made); err != nil {
		t.Fatal(err)
	}
	if gone, err := s.DeleteMedia(ctx, file.ID); err != nil || !gone {
		t.Fatal(gone, err)
	}
	got, ok, err = s.MadeByAudio(ctx, made.Audio)
	same(t, "after the file is deleted", err, []any{got, ok}, []any{made, true})
	for name, bad := range map[string]studio.Made{
		"a speed Studio does not make": {Audio: "x", Source: source, Name: "n", End: 1, Tempo: 150},
		"a stretch that ends first":    {Audio: "x", Source: source, Name: "n", Start: 5, End: 1, Tempo: 100},
		"no file":                      {Audio: "x", Source: "", Name: "n", End: 1, Tempo: 100},
	} {
		if err := s.SaveMade(ctx, bad); err == nil {
			t.Fatal("kept:", name)
		}
	}
}
