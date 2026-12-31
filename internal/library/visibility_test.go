package library

import "testing"

func TestVisibilityChangeValidation(t *testing.T) {
	valid := VisibilityChange{Visibility: "archived", Cards: []CardRevision{{CardID: "A", Revision: 0}}}
	if !ValidVisibilityChange(valid) {
		t.Fatal("valid batch rejected")
	}
	for _, change := range []VisibilityChange{{Visibility: "hidden", Cards: valid.Cards}, {Visibility: "archived"}, {Visibility: "library", Cards: []CardRevision{{CardID: "A"}, {CardID: "A"}}}, {Visibility: "archived", Cards: []CardRevision{{CardID: "../bad"}}}, {Visibility: "archived", Cards: []CardRevision{{CardID: "A", Revision: -1}}}, {Visibility: "archived", Cards: make([]CardRevision, 501)}} {
		if ValidVisibilityChange(change) {
			t.Fatal("invalid batch accepted")
		}
	}
}
