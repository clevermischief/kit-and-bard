package listening

import (
	"context"
	"errors"
	"log/slog"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	"kitandbard/internal/history"
	"kitandbard/internal/listeners"
	"kitandbard/internal/reqid"
)

const (
	refreshEvery = 5 * time.Minute
	readFresh    = 30 * time.Second // a report brings totals up to date when they are older
	chunkDays    = 14
	maxDays      = 3661
	noticeHour   = 8
	// maxListenerDays bounds a listener's report: who listened is read from History itself.
	maxListenerDays = 31
	// rules is raised when BuildDays changes what it counts.
	rules = 1
	// finishRules is raised when Finishes changes: every card is judged again over the
	// History rows still kept. 2: streamed chapters count.
	finishRules = 2
)

// State is how far the totals have been worked out. A change of rules or of the household
// timezone works them out again from the History rows still kept.
type State struct {
	Rules   int    `json:"rules"`
	Finish  int    `json:"finish_rules"`
	Zone    string `json:"zone"`
	Through string `json:"through"` // the last day worked out
	Week    string `json:"week"`    // the week and month the last notices were decided in
	Month   string `json:"month"`
}

// Played is a card one player played.
type Played struct{ CardID, PlayerID string }

// Store keeps totals and finishes beside History, in the Players store.
type Store interface {
	SettingsStore
	RowStore
	DayStore
	FinishStore
}

// SettingsStore keeps the household's choices and how far the totals have got.
type SettingsStore interface {
	ListeningState(context.Context) (State, ListeningSettings, error)
	SaveListeningState(context.Context, State) error
	SaveListeningSettings(context.Context, ListeningSettings) error
}

// RowStore reads History rows and the players they name.
type RowStore interface {
	ListeningRows(ctx context.Context, from, to int64) ([]history.Entry, error)
	ListeningCardRows(ctx context.Context, card, scope string, from int64) ([]history.Entry, error)
	ListeningPlayed(ctx context.Context, since int64) ([]Played, error)
	FirstListeningRow(context.Context) (int64, error)
	ListeningPlayers(context.Context) ([]ListeningPlayer, error)
}

// DayStore keeps the daily totals.
type DayStore interface {
	ReplaceListeningDays(ctx context.Context, first, last string, days []DayCard) error
	ListeningDays(ctx context.Context, player string) ([]DayCard, error)
	PruneListening(ctx context.Context, firstDay string, before int64) error // finishes too
}

// FinishStore keeps the finished cards.
type FinishStore interface {
	LastListeningFinish(ctx context.Context, scope, card string) (*Finish, error)
	AddListeningFinishes(context.Context, []Finish) error
	ListeningFinishes(ctx context.Context, scope string) ([]Finish, error)
}

// Listeners is who listened: saved answers, and the players linked to a child.
type Listeners interface {
	HeardBetween(ctx context.Context, from, to time.Time) ([]listeners.Heard, error)
	LinkedPlayers(ctx context.Context, listener int64) ([]string, error)
}

type Options struct {
	Store       Store
	Chapters    func(context.Context, []string) (map[string][]Chapter, error)
	Titles      func(context.Context, []string) (map[string]string, error)
	Hidden      func(card string) bool // the gift embargo; nil hides nothing
	Listeners   Listeners              // nil leaves the listener scope out
	Zone        func() *time.Location
	HistoryDays func() int
	Ready       func(kind string) // last week or month can be looked at; nil sends nothing
	Now         func() time.Time
	Logger      *slog.Logger
}

type Service struct {
	opts      Options
	mu        sync.Mutex // one refresh or settings change at a time
	state     State
	settings  ListeningSettings
	refreshed time.Time
	checked   string // the day everything a pass can still hold was judged again
}

func New(ctx context.Context, opts Options) (*Service, error) {
	if opts.Store == nil || opts.Chapters == nil || opts.Titles == nil || opts.Zone == nil || opts.HistoryDays == nil || opts.Now == nil || opts.Logger == nil {
		return nil, errors.New("listening totals need storage, a library, a timezone and a clock")
	}
	s := &Service{opts: opts}
	var err error
	s.state, s.settings, err = opts.Store.ListeningState(ctx)
	if err != nil {
		return nil, err
	}
	return s, nil
}

// Run keeps the totals up to date until ctx ends; main owns and joins it.
func (s *Service) Run(ctx context.Context) {
	defer func() {
		if recover() != nil {
			s.opts.Logger.ErrorContext(ctx, "listening totals panicked", "stack", string(debug.Stack()))
		}
	}()
	tick := time.NewTicker(refreshEvery)
	defer tick.Stop()
	for {
		work := reqid.Job(ctx, "listening-totals")
		if err := s.Refresh(work); err != nil && ctx.Err() == nil {
			s.opts.Logger.ErrorContext(work, "listening totals could not be updated; retrying", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (s *Service) zone() *time.Location {
	if zone := s.opts.Zone(); zone != nil && zone != time.Local {
		return zone
	}
	return time.UTC
}

// Refresh works out the days since the last one, the finished cards and the expiry.
func (s *Service) Refresh(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.refresh(ctx)
}

func (s *Service) refresh(ctx context.Context) error {
	now, zone := s.opts.Now(), s.zone()
	today := now.In(zone).Format(time.DateOnly)
	if err := s.refreshDays(ctx, zone, today); err != nil {
		return err
	}
	if err := s.refreshFinishes(ctx, s.judgeSince(now, today)); err != nil {
		return err
	}
	if s.checked != today {
		keep := s.totalsDays()
		if err := s.opts.Store.PruneListening(ctx, AddDays(today, -keep), now.AddDate(0, 0, -keep).UnixMilli()); err != nil {
			return err
		}
	}
	next := s.state
	next.Rules, next.Finish, next.Zone, next.Through = rules, finishRules, zone.String(), today
	ready, err := s.notices(ctx, &next, now.In(zone))
	if err != nil {
		return err
	}
	if next != s.state {
		if err := s.opts.Store.SaveListeningState(ctx, next); err != nil {
			return err
		}
	}
	s.state, s.checked, s.refreshed = next, today, now
	for _, kind := range ready {
		s.opts.Ready(kind)
	}
	return nil
}

// judgeSince is how far back played cards are looked at for a finish: everything on the
// first run and after a change of rule; once a day whatever a pass can still hold, because a card's chapters may have
// become known since; otherwise the last two days.
func (s *Service) judgeSince(now time.Time, today string) int64 {
	switch {
	case s.state.Through == "" || s.state.Finish != finishRules:
		return 0
	case s.checked != today:
		return now.Add(-PassLength).UnixMilli()
	default:
		return now.Add(-48 * time.Hour).UnixMilli()
	}
}

func (s *Service) firstStaleDay(ctx context.Context, zone *time.Location, today string) (string, error) {
	if s.state.Through != "" && s.state.Rules == rules && s.state.Zone == zone.String() {
		return AddDays(min(s.state.Through, today), -1), nil
	}
	at, err := s.opts.Store.FirstListeningRow(ctx)
	if err != nil || at == 0 {
		return "", err
	}
	if s.state.Through == "" {
		return dayOf(at, zone), nil
	}
	return AddDays(dayOf(at, zone), 1), nil // History may have dropped part of its first day
}

func (s *Service) refreshDays(ctx context.Context, zone *time.Location, today string) error {
	first, err := s.firstStaleDay(ctx, zone, today)
	if err != nil || first == "" {
		return err
	}
	for ; first <= today; first = AddDays(first, chunkDays) {
		last := min(AddDays(first, chunkDays-1), today)
		from, errFrom := DayStart(first, zone)
		to, errTo := DayStart(AddDays(last, 1), zone)
		if err := errors.Join(errFrom, errTo); err != nil {
			return err
		}
		rows, err := s.opts.Store.ListeningRows(ctx, max(0, from-history.SessionGap.Milliseconds()), to)
		if err != nil {
			return err
		}
		if err := s.opts.Store.ReplaceListeningDays(ctx, first, last, BuildDays(rows, from, to, zone)); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) refreshFinishes(ctx context.Context, since int64) error {
	played, err := s.opts.Store.ListeningPlayed(ctx, since)
	if err != nil || len(played) == 0 {
		return err
	}
	var ids []string
	for _, p := range played {
		if !slices.Contains(ids, p.CardID) {
			ids = append(ids, p.CardID)
			played = append(played, Played{CardID: p.CardID}) // everyone
		}
	}
	chapters, err := s.opts.Chapters(ctx, ids)
	if err != nil {
		return err
	}
	for _, p := range played {
		if err := s.judge(ctx, p, chapters[p.CardID]); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) judge(ctx context.Context, p Played, chapters []Chapter) error {
	if len(chapters) == 0 {
		return nil
	}
	last, err := s.opts.Store.LastListeningFinish(ctx, p.PlayerID, p.CardID)
	if err != nil {
		return err
	}
	var from int64
	if last != nil {
		from = last.RowStart
	}
	rows, err := s.opts.Store.ListeningCardRows(ctx, p.CardID, p.PlayerID, from)
	if err != nil {
		return err
	}
	found := Finishes(chapters, last, rows)
	if len(found) == 0 {
		return nil
	}
	for i := range found {
		found[i].Scope = p.PlayerID
	}
	return s.opts.Store.AddListeningFinishes(ctx, found)
}

// notices decides which reviews became ready: last week on Monday from 08:00, last month on
// the 1st from 08:00. The first run announces nothing, and neither does a silent period.
func (s *Service) notices(ctx context.Context, next *State, now time.Time) ([]string, error) {
	if s.opts.Ready == nil || now.Hour() < noticeHour {
		return nil, nil
	}
	today := now.Format(time.DateOnly)
	week, month := monday(today), today[:8]+"01"
	newWeek, newMonth := next.Week != "" && next.Week != week, next.Month != "" && next.Month != month
	next.Week, next.Month = week, month
	if !newWeek && !newMonth {
		return nil, nil
	}
	days, err := s.opts.Store.ListeningDays(ctx, "")
	if err != nil {
		return nil, err
	}
	var ready []string
	if newWeek && len(between(days, AddDays(week, -7), AddDays(week, -1))) > 0 {
		ready = append(ready, KindWeek)
	}
	if newMonth && len(between(days, addMonths(month, -1), AddDays(month, -1))) > 0 {
		ready = append(ready, KindMonth)
	}
	return ready, nil
}

func (s *Service) totalsDays() int {
	days := s.settings.TotalsDays
	if days == 0 {
		days = DefaultTotalsDays
	}
	return max(days, s.opts.HistoryDays())
}
