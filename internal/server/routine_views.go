package server

import (
	"context"

	"kitandbard/internal/routines"
)

// RoutineSource is the routine service.
type RoutineSource interface {
	RoutineEditor
	RoutineRunner
}

// RoutineEditor saves definitions.
type RoutineEditor interface {
	Routines(context.Context) ([]routines.Routine, error)
	Create(context.Context, routines.Definition) (routines.Routine, error)
	Update(context.Context, routines.Routine) (routines.Routine, error)
	Delete(context.Context, int64) error
}

// RoutineRunner starts and steers runs.
type RoutineRunner interface {
	RoutinePlans
	RunNow(context.Context, int64, string) (int64, error)
	Cancel(context.Context, int64) error
	Skip(context.Context, int64) error
	SkipSlot(context.Context, int64, string, string) error
}

// RoutinePlans reads the run log and today's start times.
type RoutinePlans interface {
	Runs(context.Context, routines.RunQuery) ([]routines.Record, error)
	Today(context.Context, string) ([]routines.Planned, error)
}

type RoutineView struct {
	ID        int64           `json:"id"`
	Revision  int64           `json:"revision"`
	UpdatedAt int64           `json:"updated_at"`
	Name      string          `json:"name"`
	Enabled   bool            `json:"enabled"`
	Days      string          `json:"days"`
	Times     []string        `json:"times"`
	Players   []string        `json:"players"`
	Steps     []routines.Step `json:"steps"`
}

type RoutineList struct {
	Routines    []RoutineView `json:"routines"`
	MaxRoutines int           `json:"max_routines"`
	MaxSteps    int           `json:"max_steps"`
	MaxTimes    int           `json:"max_times"`
}

// RoutineInput creates a routine, or replaces one at Revision.
type RoutineInput struct {
	Revision int64           `json:"revision,omitempty"`
	Name     string          `json:"name"`
	Enabled  bool            `json:"enabled"`
	Days     string          `json:"days"`
	Times    []string        `json:"times"`
	Players  []string        `json:"players"`
	Steps    []routines.Step `json:"steps"`
}

type RoutineRunRequest struct {
	PlayerID string `json:"player_id"`
}

// RoutineSlotRequest skips one of today's start times ("YYYY-MM-DD HH:MM").
type RoutineSlotRequest struct {
	PlayerID string `json:"player_id"`
	Slot     string `json:"slot"`
}

type RoutineRunReceipt struct {
	RunID int64 `json:"run_id"`
}

// RoutineRunView is one run. Notes and Detail are codes the web app translates.
type RoutineRunView struct {
	ID        int64           `json:"id"`
	RoutineID int64           `json:"routine_id"`
	Name      string          `json:"name"`
	PlayerID  string          `json:"player_id"`
	Scheduled bool            `json:"scheduled"`
	Slot      string          `json:"slot,omitempty"`
	Status    string          `json:"status"`
	Step      int             `json:"step"`
	StepCount int             `json:"step_count"`
	StepType  string          `json:"step_type,omitempty"`
	Detail    string          `json:"detail,omitempty"`
	Notes     []routines.Note `json:"notes"`
	StartedAt int64           `json:"started_at"`
	EndedAt   int64           `json:"ended_at,omitempty"`
}

// RoutineRunPage is newest first; pass the last run's started_at and id to read on.
type RoutineRunPage struct {
	Runs []RoutineRunView `json:"runs"`
}

type RoutinePlanned struct {
	RoutineID int64  `json:"routine_id"`
	Name      string `json:"name"`
	Slot      string `json:"slot"`
	StartAt   int64  `json:"start_at"`
	Status    string `json:"status"`
	RunID     int64  `json:"run_id,omitempty"`
}

type RoutineToday struct {
	Timezone string           `json:"timezone,omitempty"`
	PlayerID string           `json:"player_id"`
	Planned  []RoutinePlanned `json:"planned"`
}

// RoutineError names the invalid field; Step is 1-based, 0 for a routine field.
type RoutineError struct {
	Error string `json:"error"`
	Field string `json:"field"`
	Step  int    `json:"step"`
}

func routineView(r routines.Routine) RoutineView {
	return RoutineView{ID: r.ID, Revision: r.Revision, UpdatedAt: r.UpdatedAt.UnixMilli(), Name: r.Name, Enabled: r.Enabled,
		Days: r.Days, Times: nonNil(r.Times), Players: nonNil(r.Players), Steps: nonNil(r.Steps)}
}

func (in RoutineInput) definition() routines.Definition {
	return routines.Definition{Name: in.Name, Enabled: in.Enabled, Days: in.Days, Times: in.Times, Players: in.Players, Steps: in.Steps}
}

func runView(record routines.Record) RoutineRunView {
	run := record.Run
	view := RoutineRunView{ID: record.ID, RoutineID: run.RoutineID, Name: run.Name, PlayerID: run.PlayerID, Scheduled: run.Scheduled,
		Slot: run.Slot, Status: string(run.Status), Step: run.Step, StepCount: len(run.Steps), Detail: run.Detail,
		Notes: nonNil(run.Notes), StartedAt: run.StartedAt.UnixMilli()}
	if run.Step >= 0 && run.Step < len(run.Steps) {
		view.StepType = run.Steps[run.Step].Type
	}
	if !run.EndedAt.IsZero() {
		view.EndedAt = run.EndedAt.UnixMilli()
	}
	return view
}

func plannedView(p routines.Planned) RoutinePlanned {
	return RoutinePlanned{RoutineID: p.RoutineID, Name: p.Name, Slot: p.Slot.Key, StartAt: p.Slot.Start.UnixMilli(), Status: p.Status, RunID: p.RunID}
}

func nonNil[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}
