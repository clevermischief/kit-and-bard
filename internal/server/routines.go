package server

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"kitandbard/internal/routinerun"
	"kitandbard/internal/routines"
)

const maxRoutinePlayerID = 128

func (a *accountHandlers) mountRoutines(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/routines", a.require(true, http.HandlerFunc(a.routines)))
	mux.Handle("POST /api/v1/routines", a.require(true, http.HandlerFunc(a.createRoutine)))
	mux.Handle("PUT /api/v1/routines/{id}", a.require(true, http.HandlerFunc(a.updateRoutine)))
	mux.Handle("DELETE /api/v1/routines/{id}", a.require(true, http.HandlerFunc(a.deleteRoutine)))
	mux.Handle("POST /api/v1/routines/{id}/run", a.require(true, http.HandlerFunc(a.runRoutine)))
	mux.Handle("POST /api/v1/routines/{id}/skip", a.require(true, http.HandlerFunc(a.skipRoutineSlot)))
	mux.Handle("GET /api/v1/routines/today", a.require(true, http.HandlerFunc(a.routinesToday)))
	mux.Handle("GET /api/v1/routines/runs", a.require(true, http.HandlerFunc(a.routineRuns)))
	mux.Handle("POST /api/v1/routines/runs/{id}/cancel", a.require(true, http.HandlerFunc(a.steerRun(false))))
	mux.Handle("POST /api/v1/routines/runs/{id}/skip", a.require(true, http.HandlerFunc(a.steerRun(true))))
}

func (a *accountHandlers) routines(w http.ResponseWriter, r *http.Request) {
	if !a.routinesReady(w) {
		return
	}
	all, err := a.opts.Routines.Routines(r.Context())
	if err != nil {
		routineError(w, err)
		return
	}
	list := RoutineList{Routines: make([]RoutineView, 0, len(all)), MaxRoutines: routinerun.MaxRoutines, MaxSteps: routines.MaxSteps, MaxTimes: routines.MaxTimes}
	for _, rt := range all {
		list.Routines = append(list.Routines, routineView(rt))
	}
	replyJSON(w, http.StatusOK, list)
}

func (a *accountHandlers) createRoutine(w http.ResponseWriter, r *http.Request) {
	var input RoutineInput
	if !a.routinesReady(w) || !readJSON(w, r, &input) {
		return
	}
	saved, err := a.opts.Routines.Create(r.Context(), input.definition())
	if err != nil {
		routineError(w, err)
		return
	}
	replyJSON(w, http.StatusCreated, routineView(saved))
}

func (a *accountHandlers) updateRoutine(w http.ResponseWriter, r *http.Request) {
	id, ok := a.routineID(w, r)
	var input RoutineInput
	if !ok || !readJSON(w, r, &input) {
		return
	}
	if input.Revision < 1 {
		apiError(w, http.StatusBadRequest, "invalid_routine")
		return
	}
	saved, err := a.opts.Routines.Update(r.Context(), routines.Routine{ID: id, Revision: input.Revision, Definition: input.definition()})
	if err != nil {
		routineError(w, err)
		return
	}
	replyJSON(w, http.StatusOK, routineView(saved))
}

func (a *accountHandlers) deleteRoutine(w http.ResponseWriter, r *http.Request) {
	id, ok := a.routineID(w, r)
	if !ok {
		return
	}
	if err := a.opts.Routines.Delete(r.Context(), id); err != nil {
		routineError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *accountHandlers) runRoutine(w http.ResponseWriter, r *http.Request) {
	id, ok := a.routineID(w, r)
	var input RoutineRunRequest
	if !ok || !readJSON(w, r, &input) {
		return
	}
	if !validRoutinePlayer(input.PlayerID) {
		apiError(w, http.StatusBadRequest, "invalid_routine_player")
		return
	}
	runID, err := a.opts.Routines.RunNow(r.Context(), id, input.PlayerID)
	if err != nil {
		routineError(w, err)
		return
	}
	replyJSON(w, http.StatusAccepted, RoutineRunReceipt{RunID: runID})
}

func (a *accountHandlers) skipRoutineSlot(w http.ResponseWriter, r *http.Request) {
	id, ok := a.routineID(w, r)
	var input RoutineSlotRequest
	if !ok || !readJSON(w, r, &input) {
		return
	}
	if !validRoutinePlayer(input.PlayerID) || len(input.Slot) != 16 {
		apiError(w, http.StatusBadRequest, "invalid_routine_slot")
		return
	}
	if err := a.opts.Routines.SkipSlot(r.Context(), id, input.PlayerID, input.Slot); err != nil {
		routineError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *accountHandlers) routinesToday(w http.ResponseWriter, r *http.Request) {
	player := r.URL.Query().Get("player")
	if !a.routinesReady(w) {
		return
	}
	if !validRoutinePlayer(player) {
		apiError(w, http.StatusBadRequest, "invalid_routine_player")
		return
	}
	planned, err := a.opts.Routines.Today(r.Context(), player)
	if err != nil {
		routineError(w, err)
		return
	}
	today := RoutineToday{Timezone: a.activityLocation().String(), PlayerID: player, Planned: make([]RoutinePlanned, 0, len(planned))}
	for _, p := range planned {
		today.Planned = append(today.Planned, plannedView(p))
	}
	replyJSON(w, http.StatusOK, today)
}

// routineRuns pages the run log: ?player=&before=<started_at ms>&before_id=&limit=.
func (a *accountHandlers) routineRuns(w http.ResponseWriter, r *http.Request) {
	if !a.routinesReady(w) {
		return
	}
	query, ok := runQuery(r)
	if !ok {
		apiError(w, http.StatusBadRequest, "invalid_routine_query")
		return
	}
	records, err := a.opts.Routines.Runs(r.Context(), query)
	if err != nil {
		routineError(w, err)
		return
	}
	page := RoutineRunPage{Runs: make([]RoutineRunView, 0, len(records))}
	for _, record := range records {
		page.Runs = append(page.Runs, runView(record))
	}
	replyJSON(w, http.StatusOK, page)
}

func runQuery(r *http.Request) (routines.RunQuery, bool) {
	values := r.URL.Query()
	query := routines.RunQuery{Player: values.Get("player"), Limit: 50}
	if len(query.Player) > maxRoutinePlayerID {
		return query, false
	}
	numbers := map[string]*int64{"before": new(int64(0)), "before_id": new(int64(0)), "limit": new(int64(50))}
	for name, target := range numbers {
		if raw := values.Get(name); raw != "" {
			value, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || value < 1 {
				return query, false
			}
			*target = value
		}
	}
	if before := *numbers["before"]; before > 0 {
		query.Before, query.BeforeID = time.UnixMilli(before), *numbers["before_id"]
	}
	query.Limit = int(min(*numbers["limit"], 200))
	return query, true
}

func (a *accountHandlers) steerRun(skip bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := a.routineID(w, r)
		if !ok {
			return
		}
		err := a.opts.Routines.Cancel(r.Context(), id)
		if skip {
			err = a.opts.Routines.Skip(r.Context(), id)
		}
		if err != nil {
			routineError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (a *accountHandlers) routinesReady(w http.ResponseWriter) bool {
	if a.opts.Routines == nil {
		apiError(w, http.StatusServiceUnavailable, "routines_unavailable")
		return false
	}
	return true
}

func (a *accountHandlers) routineID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	if !a.routinesReady(w) {
		return 0, false
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		apiError(w, http.StatusNotFound, "routine_not_found")
		return 0, false
	}
	return id, true
}

func validRoutinePlayer(id string) bool {
	return id != "" && len(id) <= maxRoutinePlayerID
}

func routineError(w http.ResponseWriter, err error) {
	var invalid *routines.ValidationError
	switch {
	case errors.As(err, &invalid):
		replyJSON(w, http.StatusBadRequest, RoutineError{Error: "invalid_routine", Field: invalid.Field, Step: invalid.Step})
	case errors.Is(err, routines.ErrNotFound):
		apiError(w, http.StatusNotFound, "routine_not_found")
	case errors.Is(err, routines.ErrConflict):
		apiError(w, http.StatusConflict, "routine_changed")
	case errors.Is(err, routines.ErrInUse):
		apiError(w, http.StatusConflict, "routine_in_use")
	case errors.Is(err, routines.ErrClaimed):
		apiError(w, http.StatusConflict, "routine_slot_taken")
	case errors.Is(err, routinerun.ErrTooMany):
		apiError(w, http.StatusConflict, "too_many_routines")
	case errors.Is(err, routinerun.ErrNotAssigned):
		apiError(w, http.StatusBadRequest, "routine_not_assigned")
	default:
		apiError(w, http.StatusServiceUnavailable, "routines_unavailable")
	}
}
