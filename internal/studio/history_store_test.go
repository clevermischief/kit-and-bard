package studio

import (
	"context"
	"encoding/json"

	"kitandbard/internal/cardhistory"
)

func (f *fakeStore) RecordEdition(_ context.Context, e cardhistory.Entry) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, err := cardhistory.Read(e.Body, e.CardID)
	if err != nil {
		return err
	}
	raw, err := cardhistory.Encode(d)
	if err != nil {
		return err
	}
	if len(f.versions) > 0 && string(f.versions[len(f.versions)-1].body) == string(raw) {
		return nil
	}
	f.versions = append(f.versions, cardVersion{e.CardID, raw})
	return nil
}
func (f *fakeStore) Editions(_ context.Context, id string) ([]cardhistory.Revision, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var r []cardhistory.Revision
	for i := len(f.versions) - 1; i >= 0; i-- {
		if f.versions[i].card == id {
			r = append(r, cardhistory.Revision{Number: int64(i + 1), Digest: cardhistory.Digest(f.versions[i].body)})
		}
	}
	return r, nil
}
func (f *fakeStore) Edition(_ context.Context, id string, n int64) (json.RawMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if n < 1 || n > int64(len(f.versions)) || f.versions[n-1].card != id {
		return nil, ErrNotFound
	}
	return f.versions[n-1].body, nil
}
func (f *fakeStore) HistoryBytes(context.Context) (int64, error) { return 0, nil }
