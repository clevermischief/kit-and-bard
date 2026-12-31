// Package health turns evidence the server already holds into one verdict about
// the server's own path: the internet, Yoto and the live link to the players.
// It never probes, refreshes a token or sends a player command; the
// diagnostics worker does the probing, and the browser checks the phone's path.
package health

import (
	"time"

	"kitandbard/internal/diagnostics"
)

// Verdict states.
const (
	StateOK       = "ok"
	StateChecking = "checking"
	StateProblem  = "problem"
)

// Verdict causes, in banner priority order after the phone track.
const (
	CauseInternet    = "internet_down"
	CauseYoto        = "yoto_unreachable"
	CauseSignIn      = "sign_in"
	CauseLiveLink    = "live_link_down"
	CauseUnconfirmed = "unconfirmed" // a warning sign while automatic checks are off
)

// DetailDNS marks a Yoto cause where only name lookups failed while public DNS
// answered: the home's own DNS is the likely fault, not Yoto.
const DetailDNS = "dns"

// FleetGrace is how long every player's live link must be down before it counts.
const FleetGrace = time.Minute

// Verdict is the server track the web app shows. Times are Unix milliseconds.
type Verdict struct {
	State     string `json:"state"`
	Cause     string `json:"cause"`
	Detail    string `json:"detail"`
	Grant     string `json:"grant"` // for sign_in: "players" or "studio"
	Since     int64  `json:"since"`
	CheckedAt int64  `json:"checked_at"`
}

// Evidence is one look at local state. Grant fields hold the vault state
// ("ok", "refreshing", "not_linked", "needs_sign_in", "unavailable"), or ""
// when that module is off.
type Evidence struct {
	Players          string
	Studio           string
	Fleet            Fleet
	CircuitOpen      bool
	DiscoveryFailing bool
	Round            Round
}

// Fleet counts the visible players and their broker sessions.
type Fleet struct {
	Ready     bool
	Players   int
	Connected int
}

// Round is the latest completed diagnostics round.
type Round struct {
	Enabled   bool
	Running   bool
	CheckedAt int64
	Results   []diagnostics.Result
}

// RoundFrom reads a diagnostics report. A round's time is its newest result.
func RoundFrom(report diagnostics.Report) Round {
	r := Round{Enabled: report.Config.Enabled, Running: report.Running, Results: report.Results}
	for _, row := range report.Results {
		r.CheckedAt = max(r.CheckedAt, row.CheckedAt)
	}
	return r
}
