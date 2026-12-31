package server

import (
	"testing"
	"time"
)

func TestEmbargoDateUsesHouseholdMidnight(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ date, utc string }{{"2027-03-29", "2027-03-28T22:00:00Z"}, {"2027-12-25", "2027-12-24T23:00:00Z"}} {
		change := CardEmbargoChange{Release: "date", Date: tc.date}
		due, ok := change.deadline(loc, time.Unix(0, 0))
		if !ok || time.UnixMilli(due).UTC().Format(time.RFC3339) != tc.utc {
			t.Fatal(tc.date)
		}
	}
}
