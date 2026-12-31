package services

import (
	"errors"
	"strings"
	"testing"
)

func TestCommandsAreSentAsTheExamplesShow(t *testing.T) {
	s, f := newStandIn(t), newFixture(t)
	connection := f.connect(t, s)
	send := func(session string, in Command) (Speeds, error) {
		return f.Command(t.Context(), connection.ID, session, in)
	}

	speeds, err := send("session-6", Command{Name: ControlPause})
	same(t, "pause", err, speeds, Speeds{})
	speeds, err = send("session-6", Command{Name: ControlSkip, Seconds: -SkipSeconds})
	same(t, "skip", err, speeds, Speeds{})
	speeds, err = send("session-6", Command{Name: ControlRate, Rate: 1.25})
	same(t, "rate", err, speeds, Speeds{Rate: 1.25, Min: 0.5, Max: 3, Step: 0.05})
	speeds, err = send("session-8", Command{Name: ControlRate, Rate: 1.5})
	same(t, "rate-choices", err, speeds, Speeds{Rate: 1.5, Rates: []float64{0.75, 1, 1.25, 1.5, 2}})

	if _, err := send("session-6", Command{Name: ControlRate, Rate: 4}); !failed(err, FailUnsupported) {
		t.Fatal("rate-unsupported:", err)
	}
	if _, err := send("session-9", Command{Name: ControlRate, Rate: 1.5}); !failed(err, FailNotOffered) {
		t.Fatal("rate-not-offered:", err)
	}
	if logs := f.logs.String(); strings.Contains(logs, standInKey) {
		t.Fatalf("a command logged the key: %s", logs)
	}
}

func TestACommandTheContractDoesNotTakeIsNeverSent(t *testing.T) {
	s, f := newStandIn(t), newFixture(t)
	connection := f.connect(t, s)
	before := len(s.seen)
	for _, in := range []Command{{Name: ControlSkip, Seconds: 45}, {Name: ControlSkip}, {Name: ControlRate}, {Name: ControlRate, Rate: 9},
		{Name: ControlRate, Rate: -1}, {Name: "seek"}, {Name: "../connection"}} {
		if _, err := f.Command(t.Context(), connection.ID, "session-6", in); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%+v was not refused here: %v", in, err)
		}
	}
	if _, err := f.Command(t.Context(), connection.ID, "../streams", Command{Name: ControlPause}); !errors.Is(err, ErrInvalid) {
		t.Fatal("a session id that is no id was sent:", err)
	}
	if len(s.seen) != before {
		t.Fatalf("a refused command reached the service: %v", s.seen[before:])
	}
}

func TestEveryCommandRefusalIsReadAsTheContractMeansIt(t *testing.T) {
	refusals := map[string]string{"invalid": FailRefused, "not_granted": FailGrant, "not_found": FailNotFound, "not_offered": FailNotOffered,
		"skip_unsupported": FailUnsupported, "rate_unsupported": FailUnsupported, "unavailable": FailUnavailable, "key_invalid": FailKey}
	for _, e := range sessionExamples(t) {
		if e.Response.Status < 400 {
			continue
		}
		var refusal wireRefusal
		strict(t, e.Name, e.Response.Body, &refusal)
		got := statusFailure(e.Response.Status)
		if e.Request.Method == "POST" {
			got = failureCode(commandFailure(Failure{Code: got}))
		}
		if refusals[refusal.Error] != got {
			t.Fatalf("%s: status %d with %q is read as %q", e.Name, e.Response.Status, refusal.Error, got)
		}
	}
}

func TestWhatAServiceOffersIsKeptOnlyWhenItIsShapedRight(t *testing.T) {
	cases := []struct {
		in   wireSpeeds
		want Speeds
	}{
		{wireSpeeds{Rate: 1, Range: &wireRange{Min: 0.5, Max: 2}}, Speeds{Rate: 1, Min: 0.5, Max: 2}},
		{wireSpeeds{Rate: 1, Range: &wireRange{Min: 2, Max: 0.5}}, Speeds{Rate: 1}},
		{wireSpeeds{Rate: 1, Range: &wireRange{Min: 0, Max: 2}}, Speeds{Rate: 1}},
		{wireSpeeds{Rate: 1, Range: &wireRange{Min: 0.5, Max: 20}}, Speeds{Rate: 1}},
		{wireSpeeds{Rate: 1, Rates: []float64{1, 1, -2, 1.5, 99}}, Speeds{Rate: 1, Rates: []float64{1, 1.5}}},
	}
	for _, c := range cases {
		if got := speedsFrom(c.in); got.Rate != c.want.Rate || got.Min != c.want.Min || got.Max != c.want.Max || len(got.Rates) != len(c.want.Rates) {
			t.Fatalf("%+v: got %+v, want %+v", c.in, got, c.want)
		}
	}
	if got := controlList([]string{"pause", "jump", "pause", "rate", "shuffle"}); strings.Join(got, ",") != "pause,rate" {
		t.Fatalf("controls kept: %v", got)
	}
}
