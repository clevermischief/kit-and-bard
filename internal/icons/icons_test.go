package icons

import "testing"

func TestMergeJoinsSourcesByReference(t *testing.T) {
	cards := []Icon{
		{Ref: "yoto:#dino", Sources: FromCards, Uses: []Use{{CardID: "c1", Title: "Roar"}, {CardID: "c2", Title: "Stomp"}, {CardID: "c3", Title: "Roar"}}},
		{Ref: "yoto:#moon", Sources: FromCards, Uses: []Use{{CardID: "c1", Title: "Night"}}},
		{Ref: "bad ref", Sources: FromCards, Uses: []Use{{CardID: "c1"}}},
	}
	named := []Icon{{Ref: "yoto:#moon", Title: "Moon", Sources: FromYoto}, {Ref: "yoto:#apple", Title: "apple", Sources: FromYoto}, {Ref: "yoto:#Bee", Title: "Bee", Sources: FromYoto}}
	uploads := []Icon{{Ref: "yoto:#dino", Sources: FromUploads}, {Ref: "yoto:#zzz", Sources: FromUploads}}

	got := Merge(cards, named, uploads)
	var refs []string
	for _, icon := range got {
		refs = append(refs, icon.Ref)
	}
	want := []string{"yoto:#dino", "yoto:#moon", "yoto:#apple", "yoto:#Bee", "yoto:#zzz"}
	if len(refs) != len(want) {
		t.Fatalf("refs = %v, want %v", refs, want)
	}
	for i := range want {
		if refs[i] != want[i] {
			t.Fatalf("refs = %v, want %v", refs, want)
		}
	}
	if dino := got[0]; dino.Title != "Roar" || dino.Count != 3 || dino.Sources != FromCards|FromUploads {
		t.Fatalf("dino = %+v", dino)
	}
	if moon := got[1]; moon.Title != "Moon" || moon.Sources != FromCards|FromYoto || moon.Count != 1 {
		t.Fatalf("a Yoto name wins over a chapter title: %+v", moon)
	}
	if got[4].Title != "" {
		t.Fatalf("an unused upload has no title: %+v", got[4])
	}
}

func TestMergeBoundsUses(t *testing.T) {
	uses := make([]Use, MaxUses+5)
	for i := range uses {
		uses[i] = Use{CardID: "c", Title: "Same"}
	}
	got := Merge([]Icon{{Ref: "yoto:#a", Sources: FromCards, Uses: uses}}, []Icon{{Ref: "yoto:#a", Sources: FromCards, Uses: uses[:2]}})
	if len(got) != 1 || len(got[0].Uses) != MaxUses || got[0].Count != MaxUses+7 {
		t.Fatalf("got %d uses, count %d", len(got[0].Uses), got[0].Count)
	}
}
