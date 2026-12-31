package apikey

import (
	"slices"
	"testing"
)

// People and theme default for older clients, the first version's "linked" reads as all,
// chosen people are kept sorted, and other modes drop the list.
func TestCleanBrowsing(t *testing.T) {
	plain, err := Key{Name: "a"}.clean()
	if err != nil || plain.People != PeopleAll || plain.Theme != "system" || plain.PeopleIDs == nil {
		t.Fatal("defaults", plain, err)
	}
	if old, err := (Key{Name: "a", People: "linked"}).clean(); err != nil || old.People != PeopleAll {
		t.Fatal("the first version's default did not read as all", old, err)
	}
	chosen, err := Key{Name: "a", People: PeopleChosen, PeopleIDs: []int64{3, 1, 3}, Theme: "dim"}.clean()
	if err != nil || !slices.Equal(chosen.PeopleIDs, []int64{1, 3}) || chosen.Theme != "dim" {
		t.Fatal("chosen", chosen, err)
	}
	if all, _ := (Key{Name: "a", People: PeopleAll, PeopleIDs: []int64{2}}).clean(); len(all.PeopleIDs) != 0 {
		t.Fatal("an all-people jukebox kept a chosen list", all.PeopleIDs)
	}
	for name, bad := range map[string]Key{
		"mode":     {Name: "a", People: "everyone"},
		"theme":    {Name: "a", Theme: "neon"},
		"id":       {Name: "a", People: PeopleChosen, PeopleIDs: []int64{0}},
		"too many": {Name: "a", People: PeopleChosen, PeopleIDs: []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17}},
	} {
		if _, err := bad.clean(); err == nil {
			t.Fatal("accepted", name)
		}
	}
}

func TestShowsPerson(t *testing.T) {
	if !(Key{People: PeopleAll}).ShowsPerson(1) || (Key{People: PeopleNone}).ShowsPerson(1) {
		t.Fatal("all or none")
	}
	chosen := Key{People: PeopleChosen, PeopleIDs: []int64{2}}
	if !chosen.ShowsPerson(2) || chosen.ShowsPerson(1) {
		t.Fatal("chosen")
	}
}
