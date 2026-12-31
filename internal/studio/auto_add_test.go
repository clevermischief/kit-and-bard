package studio

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"kitandbard/internal/builder"
)

// upload puts an upload in the service as Yoto would have left it.
func (s *Service) setUpload(id, state string) {
	e := &uploadEntry{upload: Upload{ID: id, State: state}, finished: s.opts.Now()}
	if state == UploadReady {
		e.upload.Audio = &builder.AudioRef{SHA256: "sha_" + id, Format: "opus", Duration: 90, FileSize: 20}
	}
	s.mu.Lock()
	s.uploads[id] = e
	s.mu.Unlock()
}

// Example: five chapters, one still with Yoto and
// one failed, say one is on its way and one needs a look.
func TestStandingCountsFilesOnTheirWayAndFailed(t *testing.T) {
	s, _ := newTestService(t, &fakeYoto{})
	s.setUpload("up_done", UploadReady)
	s.setUpload("up_slow", UploadTranscoding)
	s.setUpload("up_bad", UploadFailed)
	d := builder.Draft{Title: "Book", Items: []builder.Item{
		audioItem("One", 60),
		{Title: "Two", Upload: "up_done"},
		{Title: "Three", Upload: "up_slow"},
		{Title: "Four", Upload: "up_bad"},
		{Title: "Five", Tracks: []builder.Track{{Title: "a", Audio: &builder.AudioRef{SHA256: "sa", Format: "opus"}}}},
	}}
	settled, got := s.Standing(d)
	if got != (Progress{Waiting: 1, Failed: 1}) {
		t.Fatalf("standing %+v", got)
	}
	if two := settled.Items[1]; two.Audio == nil || two.Audio.SHA256 != "sha_up_done" || two.Upload != "" {
		t.Fatalf("the finished upload was not written in: %+v", two)
	}
	if d.Items[1].Audio != nil || d.Items[1].Upload != "up_done" {
		t.Fatal("Standing changed the draft it was given")
	}
}

func TestStandingAfterARestart(t *testing.T) {
	s, _ := newTestService(t, &fakeYoto{})
	d := builder.Draft{Items: []builder.Item{
		{Title: "Sent before the restart", Upload: "up_gone"},
		{Title: "Copied", Tracks: []builder.Track{{Title: "piece", Copy: &builder.Copy{Job: "gone", Piece: "p1"}}}},
		{Title: "A stream", Stream: &builder.Stream{URL: "https://radio.example/live"}},
		{Title: "Nothing chosen yet"},
	}}
	if _, got := s.Standing(d); got != (Progress{Waiting: 1, Failed: 1}) {
		t.Fatalf("a forgotten upload waits and an interrupted copy failed, got %+v", got)
	}
}

func ticked(title string, items ...builder.Item) builder.Draft {
	return builder.Draft{Title: title, Items: items, AutoAdd: true}
}

// Example: a draft with the tick and one file still with Yoto is not
// added. When that file is ready it is added once, and a second signal adds nothing.
func TestAddsItselfOnceWhenTheLastFileIsReady(t *testing.T) {
	y := &fakeYoto{}
	s, store := newTestService(t, y)
	s.setUpload("up_2", UploadTranscoding)
	d, err := s.CreateDraft(t.Context(), ticked("Bedtime", audioItem("One", 60), builder.Item{Title: "Two", Upload: "up_2"}))
	if err != nil {
		t.Fatal(err)
	}
	s.addReady(t.Context())
	if len(y.created) != 0 || len(s.Added()) != 0 {
		t.Fatal("a card was added while a file was still with Yoto", y.created)
	}
	s.finish("up_2", &builder.AudioRef{SHA256: "sha_up_2", Format: "opus", Duration: 90, FileSize: 20}, "")
	s.addReady(t.Context())
	if len(y.created) != 1 || len(y.created[0].Content.Chapters) != 2 {
		t.Fatalf("want one card of two chapters, got %+v", y.created)
	}
	if url := y.created[0].Content.Chapters[1].Tracks[0].TrackURL; url != "yoto:#sha_up_2" {
		t.Fatal("the second chapter does not carry the file that finished", url)
	}
	if _, err := store.Draft(t.Context(), d.ID); err != ErrNotFound {
		t.Fatal("the draft stayed after its card was added", err)
	}
	added := s.Added()
	if len(added) != 1 || added[0].Draft != d.ID || !slices.Equal(added[0].Titles, []string{"Bedtime"}) {
		t.Fatalf("added %+v", added)
	}
	s.addReady(t.Context())
	if len(y.created) != 1 {
		t.Fatal("a second look added the card again", len(y.created))
	}
}

func TestLeavesADraftThatIsNotReadyOrDidNotAsk(t *testing.T) {
	for name, tc := range map[string]struct {
		draft builder.Draft
		edit  bool
	}{
		"no tick":       {draft: builder.Draft{Title: "Book", Items: []builder.Item{audioItem("One", 60)}}},
		"edits a card":  {draft: ticked("Book", audioItem("One", 60)), edit: true},
		"a file failed": {draft: ticked("Book", builder.Item{Title: "One", Upload: "up_bad"})},
		"no title":      {draft: ticked("", audioItem("One", 60))},
		"no file sent":  {draft: ticked("Book", builder.Item{Title: "One"})},
		"copy lost":     {draft: ticked("Book", builder.Item{Title: "One", Copy: &builder.Copy{Job: "gone", Piece: "p1", Seconds: 60}})},
	} {
		t.Run(name, func(t *testing.T) {
			y := &fakeYoto{}
			s, store := newTestService(t, y)
			s.setUpload("up_bad", UploadFailed)
			d, err := store.CreateDraft(t.Context(), time.Now(), Body{Draft: tc.draft})
			if err != nil {
				t.Fatal(err)
			}
			if tc.edit {
				d.Body.Edit = &Edit{CardID: "cardA"}
				if d, err = store.UpdateDraft(t.Context(), time.Now(), d); err != nil {
					t.Fatal(err)
				}
			}
			s.addReady(t.Context())
			after, err := store.Draft(t.Context(), d.ID)
			if err != nil || after.Revision != d.Revision || len(y.created) != 0 {
				t.Fatalf("the draft was touched: %+v %v, cards %d", after, err, len(y.created))
			}
		})
	}
}

func TestARefusalTakesTheTickOffAndIsNotTriedAgain(t *testing.T) {
	y := &fakeYoto{failAfter: 1}
	s, store := newTestService(t, y)
	d, err := s.CreateDraft(t.Context(), ticked("Book", audioItem("One", 60)))
	if err != nil {
		t.Fatal(err)
	}
	s.addReady(t.Context())
	after, err := store.Draft(t.Context(), d.ID)
	if err != nil || after.Body.AutoAdd || after.Body.AddFailed != AddFailedYoto {
		t.Fatalf("want the draft kept without its tick and with the reason, got %+v %v", after.Body, err)
	}
	if len(s.Added()) != 0 {
		t.Fatal("a refused card was reported as added")
	}
	s.addReady(t.Context())
	if len(y.created) != 1 {
		t.Fatal("Yoto was asked again without the parent", len(y.created))
	}
	// The parent opens the draft and ticks again: the reason goes and the card is added.
	again := after.Body.Draft
	again.AutoAdd = true
	saved, err := s.UpdateDraft(t.Context(), after.ID, after.Revision, again)
	if err != nil || saved.Body.AddFailed != "" {
		t.Fatalf("saving did not clear the reason: %+v %v", saved.Body, err)
	}
	s.addReady(t.Context())
	if len(y.created) != 2 || len(s.Added()) != 1 {
		t.Fatalf("want the card added after the parent asked again, got %d cards", len(y.created))
	}
}

// Two looks at once must not both ask Yoto about one draft: a card Yoto may have taken would
// be made twice. The second look waits for the first, and by then the draft has lost its tick.
func TestOnlyOneLookAddsAtATime(t *testing.T) {
	y := &fakeYoto{failAfter: 1, entered: make(chan struct{}, 2), hold: make(chan struct{})}
	s, store := newTestService(t, y)
	if _, err := s.CreateDraft(t.Context(), ticked("Book", audioItem("One", 60))); err != nil {
		t.Fatal(err)
	}
	// The write that takes the tick off is slow, so a second look let in early gets ahead of it.
	store.beforeUpdate = func() { time.Sleep(30 * time.Millisecond) }
	var wg sync.WaitGroup
	wg.Go(func() { s.addReady(t.Context()) })
	<-y.entered // the first look is asking Yoto
	wg.Go(func() { s.addReady(t.Context()) })
	time.Sleep(20 * time.Millisecond) // time for the second look to read the draft, if it may
	close(y.hold)
	wg.Wait()
	if len(y.created) != 1 {
		t.Fatalf("Yoto was asked %d times about one draft", len(y.created))
	}
}

// An open page saves the draft itself. If its save lands first, the server's own write is
// refused by the revision check and nothing is added from the older copy.
func TestAPageSaveWinsOverTheServersWrite(t *testing.T) {
	y := &fakeYoto{}
	s, store := newTestService(t, y)
	s.setUpload("up_1", UploadReady)
	stale, err := store.CreateDraft(t.Context(), time.Now(), Body{Draft: ticked("Book", builder.Item{Title: "One", Upload: "up_1"})})
	if err != nil {
		t.Fatal(err)
	}
	page := stale
	page.Body.Title = "Book, renamed on the page"
	page.Body.Items = []builder.Item{{Title: "One", Upload: "up_1"}, {Title: "Two, still being chosen"}}
	if _, err := store.UpdateDraft(t.Context(), time.Now(), page); err != nil {
		t.Fatal(err)
	}
	s.addByItself(t.Context(), stale)
	if len(y.created) != 0 {
		t.Fatalf("a card was made from a copy the page had replaced: %+v", y.created[0].Title)
	}
	now, err := store.Draft(t.Context(), stale.ID)
	if err != nil || now.Body.Title != "Book, renamed on the page" || len(now.Body.Items) != 2 {
		t.Fatalf("the page's save was lost: %+v %v", now.Body, err)
	}
	if !now.Body.AutoAdd || now.Body.AddFailed != "" {
		t.Fatalf("losing to the page was treated as a refusal: %+v", now.Body)
	}
}

// With the page closed and the server restarted, the draft still names an upload the server
// has forgotten. Saving the tick asks Yoto about it again, and the card follows.
func TestRunAddsACardWhoseUploadItHadForgotten(t *testing.T) {
	y := &fakeYoto{readyAt: 2, format: "opus"}
	s, store := newTestService(t, y)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	d, err := s.CreateDraft(t.Context(), ticked("Book", builder.Item{Title: "One", Upload: "up_1"}))
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(s.Added()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the card was never added")
		}
		time.Sleep(time.Millisecond)
	}
	y.mu.Lock()
	created := slices.Clone(y.created)
	y.mu.Unlock()
	if len(created) != 1 || created[0].Content.Chapters[0].Tracks[0].TrackURL != "yoto:#sha_up_1" {
		t.Fatalf("created %+v", created)
	}
	if _, err := store.Draft(t.Context(), d.ID); err != ErrNotFound {
		t.Fatal("the draft stayed", err)
	}
}

func TestAddedForgetsAfterADay(t *testing.T) {
	s, _ := newTestService(t, &fakeYoto{})
	now := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	s.opts.Now = func() time.Time { return now }
	s.rememberAdded(1, []PublishedCard{{Title: "Older"}}, false)
	now = now.Add(2 * time.Hour)
	s.rememberAdded(2, []PublishedCard{{Title: "Newer (1 of 2)"}, {Title: "Newer (2 of 2)"}}, false)
	if got := s.Added(); len(got) != 2 || got[0].Draft != 2 || len(got[0].Titles) != 2 {
		t.Fatalf("want the newest first, got %+v", got)
	}
	now = now.Add(23 * time.Hour)
	if got := s.Added(); len(got) != 1 || got[0].Draft != 2 {
		t.Fatalf("want only the card added within a day, got %+v", got)
	}
}

// cardPlayable answers each card's playable tracks.
type cardPlayable map[string]map[[2]string]string

func (c cardPlayable) PlayableTracks(_ context.Context, cardID string) (map[[2]string]string, error) {
	return c[cardID], nil
}

func libraryTrack(chapter, track, sha string) LibraryTrack {
	return LibraryTrack{ChapterKey: chapter, TrackKey: track, Audio: &builder.AudioRef{SHA256: sha, Format: "opus"}}
}

// Example: Listen plays the chapter's own track, not its neighbour's.
func TestListenAudioFindsTheTrackThatHoldsTheReference(t *testing.T) {
	s, store := newTestService(t, &fakeYoto{})
	if _, err := s.ListenAudio(t.Context(), "sha_two"); err != ErrNoListen {
		t.Fatal("listen without a source", err)
	}
	store.indexed["cardA"] = time.UnixMilli(1)
	store.library["cardA"] = IndexedCard{ID: "cardA", Tracks: []LibraryTrack{
		libraryTrack("01", "01", "sha_one"), libraryTrack("02", "01", "sha_two"), {ChapterKey: "03", TrackKey: "01", StreamURL: "https://radio.example/live"},
	}}
	s.opts.Playable = cardPlayable{"cardA": {
		{"01", "01"}: "https://media.example/one?sig=x", {"02", "01"}: "https://media.example/two?sig=x",
	}}
	if url, err := s.ListenAudio(t.Context(), "sha_two"); err != nil || url != "https://media.example/two?sig=x" {
		t.Fatalf("want the second chapter's own address, got %q %v", url, err)
	}
	if _, err := s.ListenAudio(t.Context(), "sha_on_no_card"); err != ErrNotFound {
		t.Fatal("audio on no card must not be found", err)
	}
}

func TestListenAudioTriesAnotherCardWhenOneNoLongerPlaysIt(t *testing.T) {
	s, store := newTestService(t, &fakeYoto{})
	for _, id := range []string{"cardA", "cardB"} {
		store.indexed[id] = time.UnixMilli(1)
		store.library[id] = IndexedCard{ID: id, Tracks: []LibraryTrack{libraryTrack("01", "01", "sha_shared")}}
	}
	// Only cardB still plays it: cardA was changed on Yoto since it was read.
	s.opts.Playable = cardPlayable{"cardA": {}, "cardB": {{"01", "01"}: "https://media.example/b?sig=x"}}
	if url, err := s.ListenAudio(t.Context(), "sha_shared"); err != nil || url != "https://media.example/b?sig=x" {
		t.Fatalf("got %q %v", url, err)
	}
}

func TestPublicationSyncFailureNeverRepeatsCreate(t *testing.T) {
	checkPublicationSync(t, true)
	checkPublicationSync(t, false)
}
func checkPublicationSync(t *testing.T, auto bool) {
	t.Helper()
	y := &fakeYoto{}
	s, _ := newTestService(t, y)
	calls := 0
	s.opts.SyncLibrary = func(_ context.Context, ids []string) error {
		calls++
		if len(y.created) != 1 || len(ids) != 1 {
			t.Fatal("sync before acceptance")
		}
		return context.DeadlineExceeded
	}
	body := ticked("Moon story", audioItem("One", 60))
	body.AutoAdd = auto
	d, err := s.CreateDraft(t.Context(), body)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("saving a draft: %v, %d syncs", err, calls)
	}
	checkPublishedWarning(t, s, d, auto)
	if calls != 1 || len(y.created) != 1 {
		t.Fatalf("auto=%v: %d syncs, %d creates", auto, calls, len(y.created))
	}
}

func checkPublishedWarning(t *testing.T, s *Service, d Draft, auto bool) {
	t.Helper()
	if auto {
		s.addReady(t.Context())
		s.addReady(t.Context())
		if added := s.Added(); len(added) != 1 || !added[0].LibrarySyncFailed {
			t.Fatalf("missing automatic sync warning: %+v", added)
		}
		return
	}
	out, err := s.Publish(t.Context(), d.ID, d.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Finished || !out.LibrarySyncFailed {
		t.Fatalf("publication must succeed with a separate sync warning: %v, %t, %t", err, out.Finished, out.LibrarySyncFailed)
	}
}
