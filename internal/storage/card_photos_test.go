package storage

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"kitandbard/internal/library"
	"kitandbard/internal/yoto"
)

func TestCardPhotoFollowsCurrentMembershipAndChecksConcurrentEdits(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	root := t.TempDir()
	s, closeStore := colourStore(t, root)
	snapshot := library.Snapshot{Cards: []yoto.LibraryCard{{ID: "A", Title: "Test", Kind: "myo"}}, SyncedAt: 1}
	if err := s.SaveLibrary(ctx, snapshot); err != nil {
		t.Fatal(err)
	}
	first, second := strings.Repeat("a", 64), strings.Repeat("b", 64)
	change := library.PhotoChange{CardID: "A", Key: first, Action: "save", JPEG: []byte("synthetic image bytes")}
	if err := s.ChangeCardPhoto(ctx, change); err != nil {
		t.Fatal(err)
	}
	if err := s.ChangeCardPhoto(ctx, change); !errors.Is(err, library.ErrPhotoChanged) {
		t.Fatal("stale insert", err)
	}
	closeStore()
	s = openTestStore(t, root)
	data, err := s.CardPhoto(ctx, first)
	if err != nil || !bytes.Equal(data, change.JPEG) {
		t.Fatal("photo lost on reopen", err)
	}
	if err := s.ChangeCardPhoto(ctx, library.PhotoChange{CardID: "A", Previous: first, Key: second, Action: "digital"}); err != nil {
		t.Fatal(err)
	}
	refs, err := s.CardPhotos(ctx)
	if err != nil || refs["A"] != (library.PhotoRef{Key: second}) {
		t.Fatal("wrong display preference", err)
	}
	if _, err := s.CardPhoto(ctx, first); err == nil {
		t.Fatal("obsolete photo URL still works")
	}
	if err := s.ChangeCardPhoto(ctx, library.PhotoChange{CardID: "A", Previous: first, Action: "delete"}); !errors.Is(err, library.ErrPhotoChanged) {
		t.Fatal("stale deletion", err)
	}
	if err := s.SaveLibrary(ctx, library.Snapshot{SyncedAt: 2}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CardPhoto(ctx, second); err == nil {
		t.Fatal("removed membership still serves its photo")
	}
}
