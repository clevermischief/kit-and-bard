package server

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strconv"
	"time"

	"kitandbard/internal/apikey"
	"kitandbard/internal/history"
)

// popularWindow is how far back Most popular looks.
const popularWindow = 30 * 24 * time.Hour

// HeraldPopular is the key's cards that were listened to in the last 30 days: most
// listened first (Cards), and most recently started first (Recent), for one of
// its people, for one of its players, or for the household. Only the orders leave the
// server, never entries, times or who listened when.
type HeraldPopular struct {
	Cards  []string `json:"cards"`
	Recent []string `json:"recent"`
}

// historyReport reads every History entry in a range, as the Activity export does.
type historyReport interface {
	HistoryReport(context.Context, history.Filter) ([]history.Entry, error)
}

// popularScope is whose listening counts: a person (their confirmed sessions, and sessions on
// their players nobody corrected, as Who listened guesses), a player, or everyone.
type popularScope struct {
	person  int64
	players []string // the person's players, for the guess
	player  string
}

func (a *accountHandlers) heraldPopularRoute(w http.ResponseWriter, r *http.Request, j apikey.Key) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	scope, ok := a.popularScope(ctx, j, r)
	if !ok {
		apiError(w, http.StatusNotFound, "person_not_allowed")
		return
	}
	cards, err := a.keyCards(ctx, j)
	source, reportable := a.opts.History.(historyReport)
	if err != nil || !reportable {
		replyJSON(w, http.StatusOK, HeraldPopular{Cards: []string{}, Recent: []string{}})
		return
	}
	now := a.opts.Now()
	from := now.Add(-popularWindow)
	entries, err := source.HistoryReport(ctx, history.Filter{From: from.UnixMilli(), To: now.UnixMilli(), Player: scope.player})
	if err != nil {
		apiError(w, http.StatusServiceUnavailable, "history_unavailable")
		return
	}
	heard := map[string][]int64{}
	if scope.person != 0 && a.opts.Heard != nil {
		corrections, err := a.opts.Heard.HeardBetween(ctx, from, now)
		if err != nil {
			apiError(w, http.StatusServiceUnavailable, "history_unavailable")
			return
		}
		for _, c := range corrections {
			heard[c.EntryID] = c.Listeners
		}
	}
	allowed := map[string]bool{}
	for _, card := range cards {
		allowed[card.ID] = true
	}
	replyJSON(w, http.StatusOK, HeraldPopular{Cards: popularCards(entries, heard, scope, allowed, now), Recent: recentCards(entries, heard, scope, allowed)})
}

// popularScope reads ?person= or ?player=; each must be one the key shows.
func (a *accountHandlers) popularScope(ctx context.Context, j apikey.Key, r *http.Request) (popularScope, bool) {
	if player := r.URL.Query().Get("player"); player != "" {
		return popularScope{player: player}, j.HasPlayer(player)
	}
	raw := r.URL.Query().Get("person")
	if raw == "" {
		return popularScope{}, true
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 1 || a.opts.Listeners == nil {
		return popularScope{}, false
	}
	overview, err := a.opts.Listeners.Overview(ctx)
	if err != nil {
		return popularScope{}, false
	}
	for _, l := range overview.Listeners {
		if l.ID == id && j.ShowsPerson(l.ID) {
			return popularScope{person: id, players: l.Players}, true
		}
	}
	return popularScope{}, false
}

// popularCards ranks cards by time listened in the entries, most first; ties by card ID.
// A person's entries are those a parent marked as theirs, and unmarked entries on their
// players (inferred from player links). Entries still playing count up to now; each counts at least a second.
func popularCards(entries []history.Entry, heard map[string][]int64, scope popularScope, allowed map[string]bool, now time.Time) []string {
	listened := map[string]int64{}
	for _, e := range entries {
		if !allowed[e.CardID] || !scopeHeard(e, heard, scope) {
			continue
		}
		end := e.EndedAt
		if end <= e.StartedAt {
			end = now.UnixMilli()
		}
		listened[e.CardID] += max(1000, end-e.StartedAt)
	}
	out := make([]string, 0, len(listened))
	for id := range listened {
		out = append(out, id)
	}
	slices.SortFunc(out, func(a, b string) int { return cmp.Or(cmp.Compare(listened[b], listened[a]), cmp.Compare(a, b)) })
	return out
}

// recentCards orders the cards by when they last started playing in the entries, most recent
// first; ties by card ID. Whose entries count is as for popularCards.
func recentCards(entries []history.Entry, heard map[string][]int64, scope popularScope, allowed map[string]bool) []string {
	latest := map[string]int64{}
	for _, e := range entries {
		if allowed[e.CardID] && scopeHeard(e, heard, scope) {
			latest[e.CardID] = max(latest[e.CardID], e.StartedAt)
		}
	}
	out := make([]string, 0, len(latest))
	for id := range latest {
		out = append(out, id)
	}
	slices.SortFunc(out, func(a, b string) int { return cmp.Or(cmp.Compare(latest[b], latest[a]), cmp.Compare(a, b)) })
	return out
}

func scopeHeard(e history.Entry, heard map[string][]int64, scope popularScope) bool {
	if scope.person == 0 {
		return true
	}
	if who, corrected := heard[e.ID]; corrected {
		return slices.Contains(who, scope.person)
	}
	return slices.Contains(scope.players, e.PlayerID)
}
