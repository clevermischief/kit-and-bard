package listening

import (
	"context"
	"errors"
	"slices"
	"time"

	"kitandbard/internal/history"
	"kitandbard/internal/listeners"
)

func (s *Service) Settings() ListeningSettingsView {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settingsView()
}

func (s *Service) settingsView() ListeningSettingsView {
	view := s.settings
	view.TotalsDays = s.totalsDays()
	view.Week, view.Month, view.Year = listed(view.Week), listed(view.Month), listed(view.Year)
	return ListeningSettingsView{Settings: view, HistoryDays: s.opts.HistoryDays(), DefaultDays: DefaultTotalsDays}
}

func listed(cards []string) []string { return append([]string{}, cards...) }

// Configure saves how long totals are kept, or the cards of one kind of review.
func (s *Service) Configure(ctx context.Context, change ListeningSettingsChange) (ListeningSettingsView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := s.changed(change)
	if err == nil {
		err = s.opts.Store.SaveListeningSettings(ctx, next)
	}
	if err != nil {
		return s.settingsView(), err
	}
	s.settings = next
	if change.TotalsDays > 0 {
		s.checked, s.refreshed = "", time.Time{} // the next refresh applies the cutoff
	}
	return s.settingsView(), nil
}

func (s *Service) changed(change ListeningSettingsChange) (ListeningSettings, error) {
	next := s.settings
	if change.Kind == "" {
		switch {
		case change.TotalsDays < max(1, s.opts.HistoryDays()) || change.TotalsDays > MaxTotalsDays:
			return next, ErrInvalid
		case change.ExpectedDays != s.totalsDays():
			return next, ErrConflict
		case change.TotalsDays < s.totalsDays() && !change.ConfirmShortening:
			return next, ErrConfirm
		}
		next.TotalsDays = change.TotalsDays
		return next, nil
	}
	if change.TotalsDays != 0 || !validCards(change.Cards) {
		return next, ErrInvalid
	}
	switch change.Kind {
	case KindWeek:
		next.Week = listed(change.Cards)
	case KindMonth:
		next.Month = listed(change.Cards)
	case KindYear:
		next.Year = listed(change.Cards)
	default:
		return next, ErrInvalid
	}
	return next, nil
}

func (s *Service) allowed(q Query) bool {
	length := DaysBetween(q.First, q.Last)
	if length == 0 || length > maxDays || q.Player != "" && q.Listener != 0 {
		return false
	}
	return q.Listener == 0 || length <= maxListenerDays && s.opts.Listeners != nil
}

// Report is the figures of one period, from totals no more than a moment old.
func (s *Service) Report(ctx context.Context, q Query) (ListeningReport, error) {
	if !s.allowed(q) {
		return ListeningReport{}, ErrInvalid
	}
	if err := s.refreshStale(ctx); err != nil {
		return ListeningReport{}, err
	}
	src, err := s.read(ctx, q)
	if err != nil {
		return ListeningReport{}, err
	}
	report := buildReport(q, src)
	return report, s.name(ctx, &report)
}

func (s *Service) refreshStale(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.opts.Now().Sub(s.refreshed) < readFresh {
		return nil
	}
	return s.refresh(ctx)
}

func (s *Service) read(ctx context.Context, q Query) (source, error) {
	zone := s.zone()
	src := source{zone: zone, today: s.opts.Now().In(zone).Format(time.DateOnly)}
	from, errFrom := DayStart(q.First, zone)
	to, errTo := DayStart(AddDays(q.Last, 1), zone)
	if errFrom != nil || errTo != nil {
		return src, ErrInvalid
	}
	names, err := s.opts.Store.ListeningPlayers(ctx)
	if err != nil {
		return src, err
	}
	first, err := s.opts.Store.FirstListeningRow(ctx)
	if err != nil {
		return src, err
	}
	src.names = names
	span := rowSpan{first: first, from: from, to: to}
	if q.Listener != 0 {
		return s.readListener(ctx, q, src, span)
	}
	if src.days, err = s.opts.Store.ListeningDays(ctx, q.Player); err != nil {
		return src, err
	}
	if len(src.days) > 0 {
		src.earliest = src.days[0].Day
	}
	if q.Player == "" || visible(names, q.Player) {
		if src.finishes, err = s.opts.Store.ListeningFinishes(ctx, q.Player); err != nil {
			return src, err
		}
	}
	return s.addRows(ctx, q, src, span)
}

// rowSpan is the period in milliseconds and the start of the first History row kept.
type rowSpan struct{ first, from, to int64 }

// addRows adds the period's own rows when History still holds them all.
func (s *Service) addRows(ctx context.Context, q Query, src source, span rowSpan) (source, error) {
	if span.first == 0 || dayOf(span.first, src.zone) > max(q.First, src.earliest) {
		return src, nil
	}
	rows, err := s.opts.Store.ListeningRows(ctx, span.from, span.to)
	if errors.Is(err, history.ErrReportTooLarge) {
		return src, nil
	}
	if err != nil {
		return src, err
	}
	src.rowsCovered = true
	src.rows = slices.DeleteFunc(clip(rows, span.from, span.to), func(e history.Entry) bool {
		return q.Player != "" && e.PlayerID != q.Player || !visible(src.names, e.PlayerID)
	})
	src.chapters, err = s.chaptersOf(ctx, src.rows)
	return src, err
}

// readListener works one listener's figures out from History rows: the period and the 32
// days before it, so that a finish can be recognised and the period before compared.
func (s *Service) readListener(ctx context.Context, q Query, src source, span rowSpan) (source, error) {
	src.earliest, src.noFirstPlay, src.rowsCovered = AddDays(q.First, -32), true, true
	from, err := DayStart(src.earliest, src.zone)
	if err != nil {
		return src, err
	}
	if span.first > from {
		src.earliest = dayOf(span.first, src.zone)
	}
	rows, err := s.opts.Store.ListeningRows(ctx, max(0, from), span.to)
	if err != nil {
		return src, err
	}
	if rows, err = s.heardBy(ctx, rows, q.Listener, rowSpan{from: max(0, from), to: span.to}); err != nil {
		return src, err
	}
	rows = slices.DeleteFunc(rows, func(e history.Entry) bool { return !visible(src.names, e.PlayerID) })
	src.days = BuildDays(rows, from, span.to, src.zone)
	if src.chapters, err = s.chaptersOf(ctx, rows); err != nil {
		return src, err
	}
	byCard := map[string][]history.Entry{}
	for _, row := range rows {
		byCard[row.CardID] = append(byCard[row.CardID], row)
	}
	for id, played := range byCard {
		src.finishes = append(src.finishes, Finishes(src.chapters[id], nil, played)...)
	}
	src.rows = clip(rows, span.from, span.to)
	return src, nil
}

// heardBy keeps the rows this listener heard: the saved answer for a row, else the children
// linked to its player.
func (s *Service) heardBy(ctx context.Context, rows []history.Entry, listener int64, span rowSpan) ([]history.Entry, error) {
	linked, err := s.opts.Listeners.LinkedPlayers(ctx, listener)
	if err != nil {
		return nil, err
	}
	saved := map[string]listeners.Heard{}
	const step = int64(30 * 24 * time.Hour / time.Millisecond)
	// A row that began before the span can carry an answer too.
	for start := max(0, span.from-24*time.Hour.Milliseconds()); start < span.to; start += step {
		answers, err := s.opts.Listeners.HeardBetween(ctx, time.UnixMilli(start), time.UnixMilli(min(span.to, start+step)))
		if err != nil {
			return nil, err
		}
		for _, answer := range answers {
			saved[answer.EntryID] = answer
		}
	}
	return slices.DeleteFunc(rows, func(e history.Entry) bool {
		if answer, ok := saved[e.ID]; ok {
			return !slices.Contains(answer.Listeners, listener)
		}
		return !slices.Contains(linked, e.PlayerID)
	}), nil
}

func visible(names []ListeningPlayer, id string) bool {
	return slices.ContainsFunc(names, func(p ListeningPlayer) bool { return p.PlayerID == id })
}

func clip(rows []history.Entry, from, to int64) []history.Entry {
	clipped := make([]history.Entry, 0, len(rows))
	for _, row := range rows {
		row.StartedAt, row.EndedAt = max(row.StartedAt, from), min(row.EndedAt, to)
		if row.EndedAt > row.StartedAt {
			clipped = append(clipped, row)
		}
	}
	return clipped
}

func (s *Service) chaptersOf(ctx context.Context, rows []history.Entry) (map[string][]Chapter, error) {
	ids := []string{}
	seen := map[string]bool{"": true}
	for _, row := range rows {
		if !seen[row.CardID] {
			seen[row.CardID] = true
			ids = append(ids, row.CardID)
		}
	}
	return s.opts.Chapters(ctx, ids)
}

// name adds card titles, and takes out every trace of a card the gift embargo hides;
// its time still counts.
func (s *Service) name(ctx context.Context, r *ListeningReport) error {
	ids := make([]string, 0, len(r.Played))
	for _, card := range r.Played {
		if card.CardID != "" {
			ids = append(ids, card.CardID)
		}
	}
	titles, err := s.opts.Titles(ctx, ids)
	if err != nil {
		return err
	}
	hidden := func(id string) bool { return id != "" && s.opts.Hidden != nil && s.opts.Hidden(id) }
	for i, card := range r.Played {
		if hidden(card.CardID) {
			r.Played[i] = ListeningCard{Milliseconds: card.Milliseconds, Days: card.Days, Finishes: card.Finishes, Hidden: true}
			continue
		}
		r.Played[i].Title = titles[card.CardID]
	}
	for _, id := range cardRefs(r) {
		if hidden(*id) {
			*id = ""
		}
	}
	r.Repeats = slices.DeleteFunc(r.Repeats, func(c ListeningChapter) bool { return hidden(c.CardID) })
	return nil
}

// cardRefs points at every card named outside the list of played cards.
func cardRefs(r *ListeningReport) []*string {
	refs := []*string{}
	for _, days := range [][]ListeningDay{r.Days, r.Calendar} {
		for i := range days {
			refs = append(refs, &days[i].CardID)
		}
	}
	for i := range r.Players {
		refs = append(refs, &r.Players[i].CardID)
	}
	if r.TopDay != nil {
		refs = append(refs, &r.TopDay.CardID)
	}
	return refs
}
