package studio

import (
	"context"
	"errors"
	"testing"

	"kitandbard/internal/yoto"
)

// Simulate a provider that committed the card, followed by shutdown before
// the response could return. The next worker must not submit another card.
type interruptedCreate struct {
	*fakeYoto
	cancel context.CancelFunc
}

func (y interruptedCreate) CreateCard(ctx context.Context, card yoto.Card) (string, error) {
	if _, err := y.fakeYoto.CreateCard(ctx, card); err != nil {
		return "", err
	}
	y.cancel()
	return "", ctx.Err()
}

func TestInterruptedAutomaticPublishStaysDisarmedAfterRestart(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	y := &fakeYoto{}
	s, store := newTestService(t, y)
	s.opts.Yoto = interruptedCreate{y, cancel}
	d, err := s.CreateDraft(ctx, ticked("Book", audioItem("One", 60)))
	if err != nil {
		t.Fatal(err)
	}
	s.addReady(ctx)
	if len(y.created) != 1 || !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatal("did not interrupt after first write")
	}
	next, err := New(s.opts)
	if err != nil {
		t.Fatal(err)
	}
	next.addReady(t.Context())
	if len(y.created) != 1 {
		t.Fatalf("restart sent %d creates for a single draft", len(y.created))
	}
	saved, err := store.Draft(t.Context(), d.ID)
	if err != nil || saved.Body.AutoAdd || saved.Body.AddFailed != AddFailedUncertain || len(saved.Body.Items) != 1 {
		t.Fatal("interrupted draft must remain available for review", err)
	}
	if _, err = next.Publish(t.Context(), d.ID, d.Revision); !errors.Is(err, ErrConflict) || len(y.created) != 1 {
		t.Fatal("stale open page was allowed to publish", err)
	}
}

func TestDelayedPublishFailureCannotDisarmANewerSave(t *testing.T) {
	s, store := newTestService(t, &fakeYoto{})
	ctx := t.Context()
	old, err := s.CreateDraft(ctx, ticked("Book", audioItem("One", 60)))
	if err != nil {
		t.Fatal(err)
	}
	saved, err := s.UpdateDraft(ctx, old.ID, old.Revision, ticked("New title", audioItem("Two", 30)))
	if err != nil {
		t.Fatal(err)
	}
	s.addFailed(ctx, old, AddFailedYoto)
	got, err := store.Draft(ctx, old.ID)
	if err != nil || got.Revision != saved.Revision || got.Body.Title != "New title" || !got.Body.AutoAdd || got.Body.AddFailed != "" {
		t.Fatal("late failure changed the newer draft", err)
	}
}
