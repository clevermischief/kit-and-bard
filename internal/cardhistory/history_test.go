package cardhistory

import (
	"bytes"
	"errors"
	"slices"
	"testing"
)

func document(t *testing.T, raw string) Document {
	t.Helper()
	d, err := Read([]byte(raw), "book")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestSnapshotCanonicalAndBounded(t *testing.T) {
	a := document(t, `{"card":{"cardId":"book","updatedAt":"today","playableUrl":"secret","metadata":{"cover":{"imageL":"https://card-content.yotoplay.com/cover"}},"content":{"foo":2},"title":"data: a story"}}`)
	b := document(t, `{"title":"data: a story","content":{"foo":2},"metadata":{"cover":{"imageL":"https://card-content.yotoplay.com/cover"}}}`)
	x, _ := Encode(a)
	y, _ := Encode(b)
	if !bytes.Equal(x, y) {
		t.Fatal(string(x), string(y))
	}
	z, err := Compress(x)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := Expand(z, int64(len(x)), Digest(x))
	if err != nil || !bytes.Equal(plain, x) {
		t.Fatal(err)
	}
	if _, err = Expand(z, MaxBytes+1, Digest(x)); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if _, err = Expand(z, int64(len(x)), Digest(z)); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}

const original = `{"title":"Book","metadata":{"cover":{"imageL":"coverA"},"description":"First"},"content":{"chapters":[{"key":"01","title":"Moon","display":{"icon16x16":"moon"},"tracks":[{"key":"1","title":"Orbit","trackUrl":"yoto:#a","format":"opus"}]},{"key":"02","title":"Stars","tracks":[]}]}}`
const revised = `{"title":"Book II","metadata":{"cover":{"imageL":"coverB"},"description":"Last"},"content":{"chapters":[{"key":"02","title":"Stars","tracks":[]},{"key":"01","title":"Luna","display":{"icon16x16":"blue"},"tracks":[{"key":"1","title":"Flight","trackUrl":"yoto:#b","format":"mp3"}]}]}}`

func TestSelectiveRestorePreservesIndependentEdits(t *testing.T) {
	old, current := document(t, original), document(t, revised)
	live := document(t, revised)
	live["title"] = "Changed elsewhere"
	live["extra"] = true
	diff := Compare(current, old, false)
	ids := []int{}
	for _, c := range diff.Changes {
		if c.Category == "icons" || c.Category == "track_names" || c.Category == "audio" || c.Category == "order" {
			ids = append(ids, c.ID)
		}
	}
	if len(ids) != 4 {
		t.Fatal(diff.Changes)
	}
	p, err := PreviewRestore(current, old, live, Selection{Changes: ids})
	if err != nil {
		t.Fatal(err)
	}
	if p.Body["title"] != "Changed elsewhere" || p.Body["extra"] != true {
		t.Fatal(p.Body)
	}
	changes := Compare(current, p.Body, false).Changes
	assertSelectedResult(t, p, changes)
	if _, err = PreviewRestore(current, old, live, Selection{Changes: []int{-1}}); !errors.Is(err, ErrSelection) {
		t.Fatal(err)
	}
}

func TestRestoreShowsMissingRowsAndIndependentChanges(t *testing.T) {
	old, current := document(t, original), document(t, revised)
	live := document(t, `{"title":"Another edit","content":{"chapters":[]}}`)
	diff := Compare(current, old, false)
	var ids []int
	for _, c := range diff.Changes {
		if c.Category == "track_names" || c.Category == "title" {
			ids = append(ids, c.ID)
		}
	}
	p, err := PreviewRestore(current, old, live, Selection{Changes: ids})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range p.Changes {
		if !c.Conflict || c.Blocked != (c.Category == "track_names") {
			t.Fatal(c)
		}
	}
	whole, err := PreviewRestore(current, old, live, Selection{Whole: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range whole.Changes {
		if c.Blocked || (c.Category == "title" && !c.Conflict) {
			t.Fatal(c)
		}
	}
}

func TestCrossCardMatchesOnlyUniqueRecordings(t *testing.T) {
	a := document(t, original)
	b := document(t, original)
	rows := b["content"].(map[string]any)["chapters"].([]any)
	rows[0].(map[string]any)["key"] = "x"
	c := Compare(a, b, true)
	if slices.ContainsFunc(c.Changes, func(v Change) bool { return v.Context == "Moon" && (v.Kind == "add" || v.Kind == "remove") }) {
		t.Fatal(c.Changes)
	}
	if !slices.ContainsFunc(c.Changes, func(v Change) bool { return v.Context == "Stars" && v.Kind == "add" }) {
		t.Fatal("empty chapter matched by position")
	}
}

func assertSelectedResult(t *testing.T, p Preview, changes []Change) {
	t.Helper()
	for _, c := range p.Changes {
		if c.Conflict || c.Blocked {
			t.Fatal(c)
		}
		if c.Category == "icons" && c.Inherited != 1 {
			t.Fatal(c)
		}
	}
	for _, cat := range []string{"title", "audio", "track_names", "order", "icons"} {
		if !slices.ContainsFunc(changes, func(c Change) bool { return c.Category == cat }) {
			t.Fatal(cat, changes)
		}
	}

}

func TestRestoreAllSelectedRowsEqualsTarget(t *testing.T) {
	base := document(t, `{"metadata":{"cover":{"imageL":"cover"}},"content":{"chapters":[{"key":"1","tracks":[{"key":"a"},{"key":"b"},{"key":"c"}]},{"key":"2","tracks":[]},{"key":"3","tracks":[]}]}}`)
	target := document(t, `{"content":{"chapters":[{"key":"3","tracks":[]},{"key":"4","tracks":[]},{"key":"1","tracks":[{"key":"c"},{"key":"d"},{"key":"a"}]}]}}`)
	delta := Compare(base, target, false)
	ids := []int{}
	for _, ch := range delta.Changes {
		ids = append(ids, ch.ID)
	}
	preview, err := PreviewRestore(base, target, base, Selection{Changes: ids})
	if err != nil {
		t.Fatal(err)
	}
	wanted, _ := Encode(target)
	got, _ := Encode(preview.Body)
	if !bytes.Equal(got, wanted) {
		t.Fatal(string(got), string(wanted))
	}
	live := document(t, `{"metadata":{"cover":{"imageL":"cover"},"external":true}}`)
	keep, err := PreviewRestore(document(t, `{"metadata":{"cover":{"imageL":"cover"}}}`), Document{}, live, Selection{Changes: []int{0}})
	if err != nil || keep.Body["metadata"].(map[string]any)["external"] != true {
		t.Fatal(keep, err)
	}
}
