package studio

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"kitandbard/internal/audiocut"
	"kitandbard/internal/services"
)

// preparingFiles is a service that answers "ask again" a number of times before it has the
// title's files, for the list and for the bytes.
type preparingFiles struct {
	*fakeFiles
	lists, opens atomic.Int64 // refusals left
	asked        atomic.Int64
}

func refusal(left *atomic.Int64) error {
	if left.Add(-1) >= 0 {
		return services.Failure{Code: services.FailPreparing, Wait: time.Millisecond}
	}
	return nil
}

func (p *preparingFiles) TitleFiles(ctx context.Context, id int64, item, listener string) (services.Files, error) {
	p.asked.Add(1)
	if err := refusal(&p.lists); err != nil {
		return services.Files{}, err
	}
	return p.fakeFiles.TitleFiles(ctx, id, item, listener)
}

func (p *preparingFiles) OpenFile(ctx context.Context, id int64, item, file, listener string) (services.FileBody, error) {
	if err := refusal(&p.opens); err != nil {
		return services.FileBody{}, err
	}
	return p.fakeFiles.OpenFile(ctx, id, item, file, listener)
}

func preparingFixture(t *testing.T) (*copyFixture, *preparingFiles, []string) {
	t.Helper()
	f := newCopyFixture(t)
	ids, source := f.ids(t), &preparingFiles{fakeFiles: f.files}
	f.opts.Files = source
	return f, source, ids
}

func TestACopyWaitsWhileTheServiceGetsTheFiles(t *testing.T) {
	f, source, ids := preparingFixture(t)
	source.lists.Store(3)
	source.opens.Store(2)
	go f.Run(t.Context())
	for i, p := range f.settled(t, f.start(t, ids...).ID).Pieces {
		if p.State != PieceReady || p.Audio == nil {
			t.Fatal(i, p)
		}
	}
	checkSent(t, f)
	if source.asked.Load() != 4 {
		t.Fatal("lists asked for:", source.asked.Load())
	}
}

// The page asks again itself, so it can say what it is waiting for and stop.
func TestThePlanDoesNotWaitForTheService(t *testing.T) {
	f, source, _ := preparingFixture(t)
	source.lists.Store(1 << 30)
	var failure services.Failure
	if _, err := f.Plan(t.Context(), 1, "item-17", audiocut.LayoutParts, 0); !errors.As(err, &failure) || failure.Code != services.FailPreparing {
		t.Fatal(err)
	}
	if source.asked.Load() != 1 {
		t.Fatal("asked", source.asked.Load())
	}
}

func TestAWaitingCopySaysSoAndCancelEndsIt(t *testing.T) {
	f, source, ids := preparingFixture(t)
	source.lists.Store(1 << 30)
	go f.Run(t.Context())
	job := f.start(t, ids...)
	waits := func(p CopyPiece) bool { return p.State == PiecePreparing }
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		if state, err := f.CopyState(job.ID); err != nil || time.Now().After(deadline) {
			t.Fatal(state, err)
		} else if !slices.ContainsFunc(state.Pieces, func(p CopyPiece) bool { return !waits(p) }) {
			break
		}
	}
	if _, err := f.CancelCopy(job.ID); err != nil {
		t.Fatal(err)
	}
	for _, p := range f.settled(t, job.ID).Pieces {
		if p.State != PieceFailed || p.Error != FailCancelled {
			t.Fatal(p)
		}
	}
	time.Sleep(20 * time.Millisecond)
	asked := source.asked.Load()
	time.Sleep(20 * time.Millisecond)
	if source.asked.Load() != asked || len(f.putter.puts) != 0 {
		t.Fatal("still asking after cancel:", asked, source.asked.Load())
	}
}

func TestACopyGivesUpOnAServiceThatNeverHasTheFilesAndCanBeTriedAgain(t *testing.T) {
	f, source, ids := preparingFixture(t)
	f.opts.Prepare = 30 * time.Millisecond
	source.lists.Store(1 << 30)
	go f.Run(t.Context())
	job := f.settled(t, f.start(t, ids[1]).ID)
	if p := job.Pieces[0]; p.State != PieceFailed || p.Error != "service_"+services.FailPreparing {
		t.Fatal(p)
	}
	source.lists.Store(0)
	if _, err := f.RetryCopy(job.ID, nil); err != nil {
		t.Fatal(err)
	}
	if p := f.settled(t, job.ID).Pieces[0]; p.State != PieceReady {
		t.Fatal(p)
	}
}
