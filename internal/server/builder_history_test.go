package server

import (
	"context"
	"encoding/json"
	"testing"

	"kitandbard/internal/cardhistory"
	"kitandbard/internal/studio"
)

type historyFixture struct{ writes int }

func (*historyFixture) Timeline(context.Context, string) (studio.Timeline, error) {
	return studio.Timeline{Editions: []cardhistory.Revision{{Number: 2, Source: "studio"}}, StoredBytes: 102}, nil
}
func (*historyFixture) CompareEditions(_ context.Context, id string, r studio.CompareRequest) (cardhistory.Comparison, error) {
	if id != "cardA" || r.Before != 2 || r.After != 1 {
		return cardhistory.Comparison{}, studio.ErrNotFound
	}
	return cardhistory.Compare(cardhistory.Document{"title": "Another"}, cardhistory.Document{"title": "Old"}, false), nil
}
func (h *historyFixture) RestoreEdition(_ context.Context, _ string, r cardhistory.Selection, apply bool) (cardhistory.Preview, error) {
	if r.From != 1 || r.Against != 2 {
		return cardhistory.Preview{}, studio.ErrInvalid
	}
	if apply {
		if r.Expected != "observed" {
			return cardhistory.Preview{}, studio.ErrCardChanged
		}
		h.writes++
	}
	return cardhistory.Preview{Expected: "observed", Changes: []cardhistory.Change{}}, nil
}
func TestCardHistoryRoutes(t *testing.T) {
	history := &historyFixture{}
	f := builderFixture(t, &fakeBuilder{BuilderHistory: history})
	const path = "/api/v1/builder/library/cardA/history"
	w := f.request(t, "GET", path, "")
	var timeline studio.Timeline
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &timeline) != nil || timeline.StoredBytes != 102 {
		t.Fatal(w.Code, w.Body)
	}
	w = f.request(t, "POST", path+"/compare", `{"before":2,"after":1}`)
	var diff cardhistory.Comparison
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &diff) != nil || len(diff.Changes) != 1 || diff.Changes[0].Category != "title" {
		t.Fatal(w.Code, w.Body)
	}
	const preview = `{"from":1,"against":2,"changes":[0]}`
	if w = f.request(t, "POST", path+"/preview", preview); w.Code != 200 || history.writes != 0 {
		t.Fatal(w.Code, w.Body)
	}
	if w = f.request(t, "POST", path+"/restore", preview); w.Code != 409 || history.writes != 0 {
		t.Fatal(w.Code, w.Body)
	}
	if w = f.request(t, "POST", path+"/restore", `{"from":1,"against":2,"changes":[0],"expected":"observed"}`); w.Code != 200 || history.writes != 1 {
		t.Fatal(w.Code, w.Body)
	}
}
