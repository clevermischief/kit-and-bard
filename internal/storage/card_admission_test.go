package storage

import (
	"context"
	"errors"
	"testing"
	"time"

	"kitandbard/internal/bookmarks"
	"kitandbard/internal/library"
)

type cardAdmissionFunc func(context.Context, []string, func(context.Context, []LibraryCardAccess) error) error

func (f cardAdmissionFunc) WithLibraryCards(ctx context.Context, ids []string, apply func(context.Context, []LibraryCardAccess) error) error {
	return f(ctx, ids, apply)
}

func TestLibraryAdmissionBlocksMembershipAndAnnotationWritesUntilBookmarkCommit(t *testing.T) {
	t.Parallel()
	s := shortcutStore(t)
	s.tenant.read.SetMaxOpenConns(1)
	base := s.LibraryAdmission()
	admission := cardAdmissionFunc(func(ctx context.Context, ids []string, apply func(context.Context, []LibraryCardAccess) error) error {
		return base.WithLibraryCards(ctx, ids, func(ctx context.Context, cards []LibraryCardAccess) error {
			assertLibraryMutationsWait(t, s)
			return apply(ctx, cards)
		})
	})
	view, err := s.PlayerCards(admission).SetBookmark(t.Context(), bookmarks.Change{CardID: "A", Enabled: true, Now: 1})
	if err != nil || !view.Enabled || view.Revision != 1 {
		t.Fatal("stable library admission did not permit the Players commit", err)
	}
	if err := s.SaveLibrary(t.Context(), library.Snapshot{SyncedAt: 2}); err != nil {
		t.Fatal("library lease was not released after the commit", err)
	}
	if _, err := cardReader(s).SetBookmark(t.Context(), bookmarks.Change{CardID: "A", Enabled: true, Revision: 1, Now: 3}); !errors.Is(err, bookmarks.ErrUnavailable) {
		t.Fatal("removed card was admitted on the next save")
	}
}

func assertLibraryMutationsWait(t *testing.T, s *Store) {
	t.Helper()
	mutations := []func(context.Context) error{
		func(ctx context.Context) error { return s.SaveLibrary(ctx, library.Snapshot{SyncedAt: 2}) },
		func(ctx context.Context) error {
			_, err := s.SaveAnnotation(ctx, library.Annotation{CardID: "A", Revision: 1, Visibility: "archived"})
			return err
		},
		func(ctx context.Context) error {
			_, err := s.SaveVisibility(ctx, library.VisibilityChange{Visibility: "archived", Cards: []library.CardRevision{{CardID: "A", Revision: 1}}})
			return err
		},
	}
	for _, mutate := range mutations {
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		err := mutate(ctx)
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal("library mutation bypassed the held admission lease", err)
		}
	}
}

func TestCancelledAdmissionCannotWriteBookmarkAndLeaseReleasesOnError(t *testing.T) {
	t.Parallel()
	s := shortcutStore(t)
	stop := errors.New("stop admission")
	err := s.LibraryAdmission().WithLibraryCards(t.Context(), nil, func(ctx context.Context, _ []LibraryCardAccess) error {
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		_, err := cardReader(s).SetBookmark(cancelled, bookmarks.Change{CardID: "A", Enabled: true, Now: 1})
		if !errors.Is(err, context.Canceled) {
			t.Fatal("cancelled waiter changed bookmark state", err)
		}
		return stop
	})
	if !errors.Is(err, stop) {
		t.Fatal(err)
	}
	view, err := cardReader(s).Bookmark(t.Context(), "A")
	if err != nil || view.Enabled || view.Revision != 0 {
		t.Fatal("admission failure leaked a mutation or retained the lease", err)
	}
}
