package studio

import (
	"context"
	"time"
)

// Kept covers in the fake store; pruning is the real store's to test.
type fakeCovers struct {
	covers   map[int64]Cover
	pictures map[string]CoverFile
}

func (f *fakeStore) SaveCover(_ context.Context, _ time.Time, c Cover) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, p := range c.Design.Pictures {
		if _, ok := f.kept.pictures[p.Picture]; !ok {
			return 0, ErrCoverInvalid
		}
	}
	if f.kept.covers == nil {
		f.kept.covers = map[int64]Cover{}
	}
	c.ID = int64(len(f.kept.covers) + 1)
	f.kept.covers[c.ID] = c
	return c.ID, nil
}

func (f *fakeStore) Cover(_ context.Context, id int64) (Cover, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if c, ok := f.kept.covers[id]; ok {
		return c, nil
	}
	return Cover{}, ErrNotFound
}

func (f *fakeStore) CoverSentTo(_ context.Context, url string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for id, c := range f.kept.covers {
		if c.SentTo == url {
			return id, nil
		}
	}
	return 0, ErrNotFound
}

func (f *fakeStore) SetCoverSent(_ context.Context, id int64, url string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.kept.covers[id]
	if !ok {
		return ErrNotFound
	}
	c.SentTo = url
	f.kept.covers[id] = c
	return nil
}

func (f *fakeStore) SaveCoverPicture(_ context.Context, _ time.Time, sha256 string, file CoverFile) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.kept.pictures == nil {
		f.kept.pictures = map[string]CoverFile{}
	}
	f.kept.pictures[sha256] = file
	return nil
}

func (f *fakeStore) CoverPicture(_ context.Context, sha256 string) (CoverFile, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if p, ok := f.kept.pictures[sha256]; ok {
		return p, nil
	}
	return CoverFile{}, ErrNotFound
}

func (f *fakeStore) CoverSeries(context.Context, int) ([]CoverSeries, error) { return nil, nil }

func (f *fakeStore) PruneCovers(context.Context, time.Time) error { return nil }
