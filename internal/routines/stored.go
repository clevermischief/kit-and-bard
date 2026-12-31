package routines

import (
	"errors"
	"time"
)

// Errors the store returns for routines and runs.
var (
	ErrNotFound = errors.New("routine not found")
	ErrConflict = errors.New("routine changed since it was loaded")
	ErrInUse    = errors.New("routine is run by another routine")
	ErrClaimed  = errors.New("start time already claimed")
	ErrBusy     = errors.New("player already has an active run")
)

// Routine is a saved definition with its revision.
type Routine struct {
	ID        int64     `json:"id"`
	Revision  int64     `json:"revision"`
	UpdatedAt time.Time `json:"updated_at"`
	Definition
}

// Record is a saved run. SavedAt is when it was last written, for Resume.
type Record struct {
	ID      int64
	Run     Run
	SavedAt time.Time
}

// Calls reports whether a step of def runs routine id.
func (def Definition) Calls(id int64) bool {
	for _, s := range def.Steps {
		if s.Type == StepRoutine && s.RoutineID == id {
			return true
		}
	}
	return false
}

// RunQuery pages the run log, newest first. An empty Player means every player; a zero
// Before starts at the newest run.
type RunQuery struct {
	Player   string
	Since    time.Time
	Before   time.Time
	BeforeID int64
	Limit    int
}
