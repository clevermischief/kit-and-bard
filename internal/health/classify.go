package health

import (
	"time"

	"kitandbard/internal/diagnostics"
)

type finding struct {
	cause, detail string
}

// roundFinding reads one round. known is false when a check was deferred, so
// the round proves nothing either way. Public DNS failing on its own is never a
// finding, and neither are artwork, icon or address checks on their own.
func roundFinding(results []diagnostics.Result) (finding, bool) {
	if len(results) == 0 {
		return finding{}, false
	}
	var r roundTally
	for _, row := range results {
		if row.Status == "deferred" {
			return finding{}, false
		}
		r.add(row)
	}
	switch {
	case !r.resolverOK && !r.webOK && !r.yotoOK:
		return finding{cause: CauseInternet}, true
	case r.apiFailed && r.lookupOnly:
		return finding{cause: CauseYoto, detail: DetailDNS}, true
	case r.apiFailed:
		return finding{cause: CauseYoto}, true
	case r.brokerFailed:
		return finding{cause: CauseLiveLink}, true
	}
	return finding{}, true
}

type roundTally struct {
	resolverOK, webOK, yotoOK bool
	apiFailed, brokerFailed   bool
	lookupOnly                bool // every failed Yoto check failed at the name lookup
	yotoFailures              int
}

func (r *roundTally) add(row diagnostics.Result) {
	ok := row.Status == "reachable"
	switch row.Kind {
	case "resolver":
		r.resolverOK = r.resolverOK || ok
		return
	case "web":
		r.webOK = r.webOK || ok
		return
	}
	r.yotoOK = r.yotoOK || ok
	if ok {
		return
	}
	r.yotoFailures++
	r.lookupOnly = (r.yotoFailures == 1 || r.lookupOnly) && row.Status == "dns_failed"
	switch row.Kind {
	case "api", "authentication":
		r.apiFailed = true
	case "broker":
		r.brokerFailed = true
	}
}

// RefreshDelay uses direct observations, never a verdict inferred from failed
// discovery: blocking discovery on its own failure would prevent recovery.
// A fresh result can end the pause early. Stale or disabled checks cannot
// block a grant indefinitely, even when automatic rounds are hours apart.
func (r Round) RefreshDelay(now time.Time) time.Duration {
	if !r.Enabled || r.CheckedAt <= 0 {
		return 0
	}
	age := now.Sub(time.UnixMilli(r.CheckedAt))
	if age < 0 || age >= diagnostics.EarlyEvery {
		return 0
	}
	// A later, unrelated probe may have been deferred. An actual failure
	// reaching the login host still counts on its own.
	for _, row := range r.Results {
		if row.Kind == "authentication" && row.Status != "deferred" && row.Status != "reachable" {
			return diagnostics.EarlyEvery - age
		}
	}
	f, known := roundFinding(r.Results)
	if known && (f.cause == CauseInternet || f.cause == CauseYoto) {
		return diagnostics.EarlyEvery - age
	}
	return 0
}
