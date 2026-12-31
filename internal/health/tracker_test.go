package health

import (
	"testing"
	"time"

	"kitandbard/internal/diagnostics"
)

var start = time.Date(2026, 11, 17, 19, 0, 0, 0, time.UTC)

func rows(statuses map[string]string) []diagnostics.Result {
	kinds := []string{"broker", "api", "authentication", "artwork", "icons", "resolver", "resolver", "web"}
	out := make([]diagnostics.Result, 0, len(kinds))
	for i, kind := range kinds {
		status := "reachable"
		if s, ok := statuses[kind]; ok {
			status = s
		}
		out = append(out, diagnostics.Result{Kind: kind, Host: kind + string(rune('a'+i)), Status: status})
	}
	return out
}

func failing(status string, kinds ...string) map[string]string {
	m := map[string]string{}
	for _, kind := range kinds {
		m[kind] = status
	}
	return m
}

type sim struct {
	t       *testing.T
	tracker Tracker
	now     time.Time
	e       Evidence
}

func newSim(t *testing.T) *sim {
	return &sim{t: t, now: start, e: Evidence{Players: "ok", Studio: "ok",
		Fleet: Fleet{Ready: true, Players: 2, Connected: 2}, Round: Round{Enabled: true}}}
}

func (s *sim) step(after time.Duration) (Verdict, bool) {
	s.now = s.now.Add(after)
	return s.tracker.Step(s.now, s.e)
}

func (s *sim) round(after time.Duration, statuses map[string]string) Verdict {
	s.now = s.now.Add(after)
	s.e.Round.CheckedAt = s.now.UnixMilli()
	s.e.Round.Results = rows(statuses)
	v, _ := s.tracker.Step(s.now, s.e)
	return v
}

func expect(t *testing.T, v Verdict, state, cause string) {
	t.Helper()
	if v.State != state || v.Cause != cause {
		t.Fatalf("verdict %s/%s, want %s/%s", v.State, v.Cause, state, cause)
	}
}

func TestOneFailedRoundOnlyChecksAndTwoConfirm(t *testing.T) {
	s := newSim(t)
	down := failing("tcp_failed", "broker", "api", "authentication", "artwork", "icons", "resolver", "web")
	v := s.round(time.Minute, down)
	expect(t, v, StateChecking, "")
	if _, want := s.step(time.Second); !want {
		t.Fatal("unconfirmed finding did not ask for an early round")
	}
	first := s.now
	v = s.round(5*time.Minute, down)
	expect(t, v, StateProblem, CauseInternet)
	if v.Since > first.UnixMilli() {
		t.Fatal("since is not when the trouble was first seen")
	}
}

func TestPublicDNSOrArtworkAloneIsNeverACause(t *testing.T) {
	for name, statuses := range map[string]map[string]string{
		"resolvers": failing("resolver_failed", "resolver"),
		"artwork":   failing("tcp_failed", "artwork", "icons"),
		"address":   failing("http_failed", "web"),
	} {
		t.Run(name, func(t *testing.T) {
			s := newSim(t)
			s.round(time.Minute, statuses)
			expect(t, s.round(5*time.Minute, statuses), StateOK, "")
		})
	}
}

func TestDeferredRoundsProveNothing(t *testing.T) {
	s := newSim(t)
	statuses := failing("tcp_failed", "api")
	statuses["broker"] = "deferred"
	s.round(time.Minute, statuses)
	expect(t, s.round(5*time.Minute, statuses), StateOK, "")
}

func TestYotoLookupFailuresPointAtHomeDNS(t *testing.T) {
	s := newSim(t)
	lookups := failing("dns_failed", "broker", "api", "authentication", "artwork", "icons")
	s.round(time.Minute, lookups)
	v := s.round(5*time.Minute, lookups)
	expect(t, v, StateProblem, CauseYoto)
	if v.Detail != DetailDNS {
		t.Fatal("lookup-only failure lost its DNS detail")
	}
	mixed := failing("dns_failed", "api")
	mixed["authentication"] = "tls_failed"
	s = newSim(t)
	s.round(time.Minute, mixed)
	if v := s.round(5*time.Minute, mixed); v.Cause != CauseYoto || v.Detail != "" {
		t.Fatal("a connection failure was blamed on DNS")
	}
}

func TestLiveLinkSignNeedsAMinuteThenOneRound(t *testing.T) {
	s := newSim(t)
	s.round(time.Minute, nil) // a clean round before the trouble
	s.e.Fleet.Connected = 0
	s.step(time.Second) // first seen down
	v, want := s.step(59 * time.Second)
	expect(t, v, StateOK, "")
	if want {
		t.Fatal("asked for a round inside the grace period")
	}
	v, want = s.step(time.Second)
	expect(t, v, StateChecking, "")
	if !want {
		t.Fatal("warning sign did not ask for a round")
	}
	v = s.round(20*time.Second, nil)
	expect(t, v, StateProblem, CauseLiveLink)
	if _, want := s.step(time.Second); want {
		t.Fatal("kept asking after the sign was confirmed")
	}
	s.e.Fleet.Connected = 2
	if _, want := s.step(time.Second); !want {
		t.Fatal("recovery was not confirmed with a round")
	}
	expect(t, s.round(time.Minute, nil), StateOK, "")
}

func TestARoundFromBeforeTheSignDoesNotConfirmIt(t *testing.T) {
	s := newSim(t)
	s.round(time.Minute, nil)
	s.e.CircuitOpen = true
	v, want := s.step(time.Second)
	expect(t, v, StateChecking, "")
	if !want {
		t.Fatal("open circuit did not ask for a round")
	}
	expect(t, s.round(time.Minute, nil), StateProblem, CauseYoto)
}

func TestACauseLastsAsLongAsItsWarningSign(t *testing.T) {
	s := newSim(t)
	s.e.DiscoveryFailing = true
	s.step(time.Second)
	broker := failing("tls_failed", "broker")
	expect(t, s.round(time.Minute, broker), StateProblem, CauseLiveLink)
	// The broker answers again but discovery still fails: the API sign names it.
	expect(t, s.round(5*time.Minute, nil), StateProblem, CauseYoto)
	s.e.DiscoveryFailing = false
	if v, want := s.step(time.Second); v.Cause != CauseYoto || !want {
		t.Fatal("recovery was not confirmed with a round")
	}
	expect(t, s.round(time.Minute, nil), StateOK, "")
}

func TestRoundOnlyCauseClearsOnACleanRound(t *testing.T) {
	s := newSim(t)
	api := failing("tcp_failed", "api", "authentication")
	s.round(time.Minute, api)
	expect(t, s.round(5*time.Minute, api), StateProblem, CauseYoto)
	if _, want := s.step(time.Second); !want {
		t.Fatal("no recovery round requested")
	}
	expect(t, s.round(5*time.Minute, nil), StateOK, "")
}

func TestSignInWaitsBehindInternetAndYoto(t *testing.T) {
	s := newSim(t)
	s.e.Players = "needs_sign_in"
	v, _ := s.step(time.Second)
	expect(t, v, StateProblem, CauseSignIn)
	if v.Grant != "players" {
		t.Fatal("wrong grant")
	}
	down := failing("tcp_failed", "broker", "api", "authentication", "artwork", "icons", "resolver", "web")
	s.round(time.Minute, down)
	expect(t, s.round(5*time.Minute, down), StateProblem, CauseInternet)
	s = newSim(t)
	s.e.Studio = "needs_sign_in"
	if v, _ := s.step(time.Second); v.Cause != CauseSignIn || v.Grant != "studio" {
		t.Fatal("Studio sign-in not reported")
	}
}

func TestSignsNeedALinkedAccount(t *testing.T) {
	s := newSim(t)
	s.e.Players = "not_linked"
	s.e.Fleet = Fleet{Ready: true, Players: 2}
	s.e.DiscoveryFailing = true
	if v, want := s.step(2 * time.Minute); v.State != StateOK || want {
		t.Fatal("an unlinked account raised a warning sign")
	}
}

func TestDisabledChecksReportUnconfirmedAndNeverAsk(t *testing.T) {
	s := newSim(t)
	s.e.Round.Enabled = false
	s.e.CircuitOpen = true
	v, want := s.step(time.Second)
	expect(t, v, StateProblem, CauseUnconfirmed)
	if want {
		t.Fatal("asked for an early round with automatic checks off")
	}
}

func TestNoEarlyRoundWhileOneRuns(t *testing.T) {
	s := newSim(t)
	s.e.CircuitOpen = true
	s.e.Round.Running = true
	if _, want := s.step(time.Second); want {
		t.Fatal("asked while a round runs")
	}
}

func TestRoundFromUsesNewestResult(t *testing.T) {
	r := RoundFrom(diagnostics.Report{Config: diagnostics.Config{Enabled: true}, Running: true,
		Results: []diagnostics.Result{{CheckedAt: 5}, {CheckedAt: 9}, {CheckedAt: 7}}})
	if r.CheckedAt != 9 || !r.Enabled || !r.Running || len(r.Results) != 3 {
		t.Fatalf("round %+v", r)
	}
}
