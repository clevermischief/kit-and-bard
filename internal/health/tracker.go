package health

import (
	"time"

	"kitandbard/internal/diagnostics"
)

// Tracker turns a stream of Evidence into verdicts. It is pure: time
// comes in with each step. A cause needs two signals before it shows: two
// rounds that agree, or a warning sign confirmed by one round that ran after the
// sign began. It clears on two signals too: a clean round with no warning sign.
// While a sign lasts, each round that localises nothing is read as the sign's
// cause, so trouble the server can still see never clears. Tracker is not safe
// for concurrent use.
type Tracker struct {
	downSince    time.Time // every visible player's live link has been down since
	signSince    time.Time // the current warning sign began
	signInSince  time.Time
	roundAt      int64 // the last round read
	signedRound  bool  // a round has completed since the warning sign began
	pending      finding
	pendingSince time.Time
	active       finding
	since        time.Time
}

type signs struct {
	live, api bool
}

func (s signs) any() bool { return s.live || s.api }

// Step reads one look at the evidence. It returns the verdict and whether an
// early diagnostics round would help; the caller's request enforces the floor.
func (t *Tracker) Step(now time.Time, e Evidence) (Verdict, bool) {
	s := t.signs(now, e)
	if e.Round.CheckedAt > t.roundAt {
		t.roundAt = e.Round.CheckedAt
		bySign := s.any() && e.Round.CheckedAt >= t.signSince.UnixMilli()
		t.signedRound = t.signedRound || bySign
		t.observe(now, e.Round.Results, s, bySign)
	}
	return t.verdict(now, e, s), t.wantCheck(s, e.Round)
}

func (t *Tracker) signs(now time.Time, e Evidence) signs {
	linked := e.Players == "ok" || e.Players == "refreshing"
	down := linked && e.Fleet.Ready && e.Fleet.Players > 0 && e.Fleet.Connected == 0
	if !down {
		t.downSince = time.Time{}
	} else if t.downSince.IsZero() {
		t.downSince = now
	}
	s := signs{live: down && now.Sub(t.downSince) >= FleetGrace, api: e.CircuitOpen || (linked && e.DiscoveryFailing)}
	if !s.any() {
		t.signSince, t.signedRound = time.Time{}, false
	} else if t.signSince.IsZero() {
		t.signSince = now
	}
	return s
}

func (t *Tracker) observe(now time.Time, results []diagnostics.Result, s signs, bySign bool) {
	f, known := roundFinding(results)
	if !known {
		return
	}
	if f.cause == "" && bySign {
		f = passiveFinding(s) // The round localised nothing, so the warning sign names it.
	}
	if f.cause == "" {
		// Reached with a sign only for a round that ended before the sign began.
		t.pending = finding{}
		if !s.any() {
			t.active = finding{}
		}
		return
	}
	if f != t.pending && !bySign && f.cause != t.active.cause {
		t.pending, t.pendingSince = f, now
		return
	}
	start := now
	if bySign && t.signSince.Before(start) {
		start = t.signSince
	}
	if f == t.pending && t.pendingSince.Before(start) {
		start = t.pendingSince
	}
	if f.cause != t.active.cause {
		t.since = start
	}
	t.active, t.pending = f, finding{}
}

func passiveFinding(s signs) finding {
	if s.api {
		return finding{cause: CauseYoto}
	}
	if s.live {
		return finding{cause: CauseLiveLink}
	}
	return finding{}
}

// wantCheck asks for a round when a warning sign has no round after it, when
// one round's finding awaits confirmation, or to confirm recovery once the
// signs have gone. Disabled automatic checks never start early ones.
func (t *Tracker) wantCheck(s signs, r Round) bool {
	if !r.Enabled || r.Running {
		return false
	}
	return (s.any() && !t.signedRound) || t.pending.cause != "" || (t.active.cause != "" && !s.any())
}

func (t *Tracker) verdict(now time.Time, e Evidence, s signs) Verdict {
	v := Verdict{State: StateOK, CheckedAt: e.Round.CheckedAt}
	grant := signInGrant(e)
	if grant == "" {
		t.signInSince = time.Time{}
	} else if t.signInSince.IsZero() {
		t.signInSince = now
	}
	switch {
	case t.active.cause == CauseInternet || t.active.cause == CauseYoto:
		// Signing in cannot work while the internet or Yoto is out of reach.
		v.State, v.Cause, v.Detail, v.Since = StateProblem, t.active.cause, t.active.detail, t.since.UnixMilli()
	case grant != "":
		v.State, v.Cause, v.Grant, v.Since = StateProblem, CauseSignIn, grant, t.signInSince.UnixMilli()
	case t.active.cause != "":
		v.State, v.Cause, v.Detail, v.Since = StateProblem, t.active.cause, t.active.detail, t.since.UnixMilli()
	case s.any() && !e.Round.Enabled:
		v.State, v.Cause, v.Since = StateProblem, CauseUnconfirmed, t.signSince.UnixMilli()
	case s.any():
		v.State, v.Since = StateChecking, t.signSince.UnixMilli()
	case t.pending.cause != "":
		v.State, v.Since = StateChecking, t.pendingSince.UnixMilli()
	}
	return v
}

func signInGrant(e Evidence) string {
	if e.Players == "needs_sign_in" {
		return "players"
	}
	if e.Studio == "needs_sign_in" {
		return "studio"
	}
	return ""
}
