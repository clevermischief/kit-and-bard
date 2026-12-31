package diagnostics

import (
	"kitandbard/internal/zone"
	"time"
)

// Two failed rounds open an incident; two successful rounds close it. DNS
// resolver trouble is a separate notice, never a general Internet-down claim.
// Notices show on the Status page and, through Options.Notice, go to alert channels.
// Quiet hours use the household timezone.
func (s *Service) observeLocked(results []Result, now time.Time) {
	failed, resolverFailed, unknown := classify(results)
	if unknown {
		s.failures, s.successes = 0, 0
		return
	}
	if failed || resolverFailed {
		s.failures++
		s.successes = 0
	} else {
		s.successes++
		s.failures = 0
	}
	wanted := ""
	if s.failures >= 2 {
		s.incident = true
		wanted = "dependency_unreachable"
		if !failed {
			wanted = "resolver_unreachable"
		}
	} else if s.incident && s.successes >= 2 {
		s.incident = false
		wanted = "recovered"
	}
	if wanted != "" {
		s.pending = wanted
	}
	// Keep only the current transition through quiet hours; an outage that
	// recovers before morning must not release a stale outage notice.
	wanted = s.pending
	cfg := s.report.Config
	if !cfg.Notices || wanted == "" || wanted == s.report.Notice || zone.QuietHour(now.Hour(), cfg.QuietStart, cfg.QuietEnd) {
		return
	}
	s.report.Notice, s.report.NoticeAt = wanted, now.UnixMilli()
	s.pending = ""
	if s.opts.Notice != nil {
		s.opts.Notice(wanted)
	}
}

func classify(results []Result) (failed, resolverFailed, unknown bool) {
	for _, row := range results {
		switch {
		case row.Status == "deferred":
			unknown = true
		case row.Status == "reachable":
		case row.Kind == "web": // The address check never raises a notice by itself.
		case row.Kind == "resolver":
			resolverFailed = true
		default:
			failed = true
		}
	}
	return
}
