package routinerun

import (
	"context"
	"errors"
	"time"

	"kitandbard/internal/routines"
)

// MaxRoutines bounds one household's routines.
const MaxRoutines = 50

var ErrTooMany = errors.New("too many routines")

// Definitions is the routine storage the dashboard edits.
type Definitions interface {
	Routines(ctx context.Context) ([]routines.Routine, error)
	CreateRoutine(ctx context.Context, def routines.Definition, now time.Time) (routines.Routine, error)
	UpdateRoutine(ctx context.Context, r routines.Routine, now time.Time) (routines.Routine, error)
	DeleteRoutine(ctx context.Context, id int64) error
}

// RunLog reads saved runs.
type RunLog interface {
	RoutineRuns(ctx context.Context, query routines.RunQuery) ([]routines.Record, error)
}

// Lookup answers whether an ID exists now; the service builds one per save.
type Lookup func(ctx context.Context) (func(string) bool, error)

type ServiceOptions struct {
	Definitions Definitions
	Runs        RunLog
	Runner      *Runner
	Cards       Lookup // cards in the household library
	Players     Lookup // known players
	Now         func() time.Time
	Location    func() *time.Location // the household timezone, read on each use
}

// Service is what the dashboard routes use. Saves are validated against the
// library, the players and the other routines, then the runner reloads.
type Service struct {
	opts ServiceOptions
}

func NewService(opts ServiceOptions) (*Service, error) {
	if opts.Definitions == nil || opts.Runs == nil || opts.Runner == nil || opts.Cards == nil || opts.Players == nil || opts.Now == nil || opts.Location == nil {
		return nil, errors.New("routine service is missing a dependency")
	}
	return &Service{opts: opts}, nil
}

func (s *Service) Routines(ctx context.Context) ([]routines.Routine, error) {
	return s.opts.Definitions.Routines(ctx)
}

func (s *Service) Create(ctx context.Context, def routines.Definition) (routines.Routine, error) {
	all, err := s.opts.Definitions.Routines(ctx)
	if err != nil {
		return routines.Routine{}, err
	}
	if len(all) >= MaxRoutines {
		return routines.Routine{}, ErrTooMany
	}
	clean, err := s.validate(ctx, def, all, 0)
	if err != nil {
		return routines.Routine{}, err
	}
	saved, err := s.opts.Definitions.CreateRoutine(ctx, clean, s.opts.Now())
	if err == nil {
		s.opts.Runner.Changed()
	}
	return saved, err
}

// Update saves r if r.Revision is still current.
func (s *Service) Update(ctx context.Context, r routines.Routine) (routines.Routine, error) {
	all, err := s.opts.Definitions.Routines(ctx)
	if err != nil {
		return routines.Routine{}, err
	}
	clean, err := s.validate(ctx, r.Definition, all, r.ID)
	if err != nil {
		return routines.Routine{}, err
	}
	r.Definition = clean
	saved, err := s.opts.Definitions.UpdateRoutine(ctx, r, s.opts.Now())
	if err == nil {
		s.opts.Runner.Changed()
	}
	return saved, err
}

// Delete removes a routine no other routine runs. Its runs already going carry on: they
// copied its steps.
func (s *Service) Delete(ctx context.Context, id int64) error {
	err := s.opts.Definitions.DeleteRoutine(ctx, id)
	if err == nil {
		s.opts.Runner.Changed()
	}
	return err
}

func (s *Service) validate(ctx context.Context, def routines.Definition, all []routines.Routine, self int64) (routines.Definition, error) {
	cards, err := s.opts.Cards(ctx)
	if err != nil {
		return routines.Definition{}, err
	}
	players, err := s.opts.Players(ctx)
	if err != nil {
		return routines.Definition{}, err
	}
	known := map[int64]bool{}
	for _, rt := range all {
		known[rt.ID] = true
	}
	return routines.Validate(def, routines.Refs{Card: cards, Player: players, Routine: func(id int64) bool { return known[id] }, Self: self})
}

func (s *Service) RunNow(ctx context.Context, id int64, player string) (int64, error) {
	return s.opts.Runner.RunNow(ctx, id, player)
}

func (s *Service) Cancel(ctx context.Context, runID int64) error {
	return s.opts.Runner.Cancel(ctx, runID)
}

func (s *Service) Skip(ctx context.Context, runID int64) error { return s.opts.Runner.Skip(ctx, runID) }

func (s *Service) SkipSlot(ctx context.Context, id int64, player, slot string) error {
	return s.opts.Runner.SkipSlot(ctx, id, player, slot)
}

func (s *Service) Runs(ctx context.Context, query routines.RunQuery) ([]routines.Record, error) {
	return s.opts.Runs.RoutineRuns(ctx, query)
}

// Today is player's plan for today: each start time and what became of it.
func (s *Service) Today(ctx context.Context, player string) ([]routines.Planned, error) {
	all, err := s.opts.Definitions.Routines(ctx)
	if err != nil {
		return nil, err
	}
	now := s.opts.Now()
	loc := s.opts.Location()
	local := now.In(loc)
	midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	runs, err := s.opts.Runs.RoutineRuns(ctx, routines.RunQuery{Player: player, Since: midnight})
	if err != nil {
		return nil, err
	}
	return routines.Today(all, player, runs, now, loc), nil
}
