package listenreport

import (
	"context"
	"slices"
	"time"

	"kitandbard/internal/history"
)

// listenersFor is who a stretch is reported for, as the service's listener ids. The listener
// is the first of: the answer saved in Who listened for the stretch's Activity entries (a
// parent's, or the jukebox child), the children linked to the player (inferred from player links),
// each mapped through the parent's Who is who; then the default listener; else no one. A
// saved "Nobody we know" is never reported.
func (r *Reporter) listenersFor(ctx context.Context, s stretch, set Settings) ([]string, string, error) {
	from, to := s.started, s.ended
	if s.inferred {
		from = s.ended // Who listened to the play that was seen after the gap
	}
	entries, err := r.opts.Activity.HistoryReport(ctx, history.Filter{From: from, To: to + 1, Player: s.player})
	if err != nil {
		return nil, "", err
	}
	entries = slices.DeleteFunc(entries, func(e history.Entry) bool { return e.CardID != s.card })
	profiles, answered, err := r.answered(ctx, entries)
	if err != nil {
		return nil, "", err
	}
	if answered && len(profiles) == 0 {
		return nil, dropNobodyKnown, nil
	}
	if !answered {
		if profiles, err = r.linked(ctx, s.player); err != nil {
			return nil, "", err
		}
	}
	var out []string
	for _, profile := range profiles {
		if listener, ok := set.Who[profile]; ok && !slices.Contains(out, listener) {
			out = append(out, listener)
		}
	}
	if len(out) == 0 && set.Default != "" {
		out = []string{set.Default}
	}
	if len(out) == 0 {
		return nil, dropNoListener, nil
	}
	return out, "", nil
}

// answered is the profiles saved for the entries, and whether any entry has an answer at all.
func (r *Reporter) answered(ctx context.Context, entries []history.Entry) ([]int64, bool, error) {
	if len(entries) == 0 {
		return nil, false, nil
	}
	first, last := entries[0].StartedAt, entries[0].StartedAt
	ids := map[string]bool{}
	for _, e := range entries {
		first, last, ids[e.ID] = min(first, e.StartedAt), max(last, e.StartedAt), true
	}
	saved, err := r.opts.Activity.HeardBetween(ctx, time.UnixMilli(first), time.UnixMilli(last+1))
	if err != nil {
		return nil, false, err
	}
	var profiles []int64
	answered := false
	for _, heard := range saved {
		if !ids[heard.EntryID] {
			continue
		}
		answered = true
		for _, id := range heard.Listeners {
			if !slices.Contains(profiles, id) {
				profiles = append(profiles, id)
			}
		}
	}
	return profiles, answered, nil
}

// linked is the profiles linked to a player.
func (r *Reporter) linked(ctx context.Context, player string) ([]int64, error) {
	overview, err := r.opts.Activity.Overview(ctx)
	if err != nil {
		return nil, err
	}
	var out []int64
	for _, p := range overview.Listeners {
		if slices.Contains(p.Players, player) {
			out = append(out, p.ID)
		}
	}
	slices.Sort(out)
	return out, nil
}
