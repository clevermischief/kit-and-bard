package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"time"

	"kitandbard/internal/routines"
	"kitandbard/internal/storage/playersdb"
)

// A run is saved whole as JSON after every change; the columns copy what is
// queried. The partial unique indexes claim a start time once and allow one active run
// per player.

const maxRunPage = 200

func runRecord(row playersdb.RoutineRun) (routines.Record, error) {
	var run routines.Run
	if err := json.Unmarshal([]byte(row.State), &run); err != nil {
		return routines.Record{}, errors.New("invalid routine run state")
	}
	return routines.Record{ID: row.ID, Run: run, SavedAt: time.UnixMilli(row.SavedAt)}, nil
}

func runRecords(rows []playersdb.RoutineRun, err error) ([]routines.Record, error) {
	if err != nil {
		return nil, err
	}
	records := make([]routines.Record, 0, len(rows))
	for _, row := range rows {
		record, err := runRecord(row)
		if err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	return records, nil
}

func nullableTime(t time.Time) sql.NullInt64 {
	if t.IsZero() {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: t.UnixMilli(), Valid: true}
}

// StartRoutineRun saves the runs a new start ends (superseded or chained from) and
// inserts the new run, in one transaction. It returns ErrBusy when the player still has
// another active run and ErrClaimed when the run's start time was already taken. A final
// run (a skipped start time) only claims its slot.
func (s *Store) StartRoutineRun(ctx context.Context, ended []routines.Record, run routines.Run, now time.Time) (int64, error) {
	state, err := json.Marshal(run)
	if err != nil {
		return 0, err
	}
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	for _, record := range ended {
		if err := saveRun(ctx, q, record, now); err != nil {
			return 0, err
		}
	}
	if run.Status.Active() {
		if _, err := q.ActiveRoutineRunID(ctx, run.PlayerID); err == nil {
			return 0, routines.ErrBusy
		} else if !errors.Is(err, sql.ErrNoRows) {
			return 0, err
		}
	}
	slot := sql.NullString{String: run.Slot, Valid: run.Slot != ""}
	id, err := q.InsertRoutineRun(ctx, playersdb.InsertRoutineRunParams{RoutineID: run.RoutineID, DeviceID: run.PlayerID, Scheduled: boolInt(run.Scheduled),
		Slot: slot, Depth: int64(run.Depth), Status: string(run.Status), Step: int64(run.Step), State: string(state),
		NextWakeAt: nullableTime(routines.NextWake(run)), StartedAt: run.StartedAt.UnixMilli(), EndedAt: nullableTime(run.EndedAt),
		Detail: run.Detail, SavedAt: now.UnixMilli()})
	if errors.Is(err, sql.ErrNoRows) {
		return 0, routines.ErrClaimed
	}
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// SaveRoutineRun writes a run's new state.
func (s *Store) SaveRoutineRun(ctx context.Context, record routines.Record, now time.Time) error {
	return saveRun(ctx, playersdb.New(s.tenant.write), record, now)
}

func saveRun(ctx context.Context, q *playersdb.Queries, record routines.Record, now time.Time) error {
	run := record.Run
	state, err := json.Marshal(run)
	if err != nil {
		return err
	}
	next := sql.NullInt64{}
	if run.Status.Active() {
		next = nullableTime(routines.NextWake(run))
	}
	count, err := q.SaveRoutineRun(ctx, playersdb.SaveRoutineRunParams{Status: string(run.Status), Step: int64(run.Step), State: string(state),
		NextWakeAt: next, EndedAt: nullableTime(run.EndedAt), Detail: run.Detail, SavedAt: now.UnixMilli(), ID: record.ID})
	if err == nil && count == 0 {
		return routines.ErrNotFound
	}
	return err
}

func (s *Store) RoutineRun(ctx context.Context, id int64) (routines.Record, error) {
	row, err := playersdb.New(s.tenant.read).RoutineRun(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return routines.Record{}, routines.ErrNotFound
	}
	if err != nil {
		return routines.Record{}, err
	}
	return runRecord(row)
}

// ActiveRoutineRuns returns the waiting and running runs, for the runtime to resume.
func (s *Store) ActiveRoutineRuns(ctx context.Context) ([]routines.Record, error) {
	return runRecords(playersdb.New(s.tenant.read).ActiveRoutineRuns(ctx))
}

// RoutineRuns pages the run log, newest first.
func (s *Store) RoutineRuns(ctx context.Context, query routines.RunQuery) ([]routines.Record, error) {
	limit := query.Limit
	if limit <= 0 || limit > maxRunPage {
		limit = maxRunPage
	}
	beforeAt, beforeID := int64(math.MaxInt64), int64(math.MaxInt64)
	if !query.Before.IsZero() {
		beforeAt, beforeID = query.Before.UnixMilli(), query.BeforeID
	}
	return runRecords(playersdb.New(s.tenant.read).RoutineRuns(ctx, playersdb.RoutineRunsParams{DeviceID: query.Player, Since: query.Since.UnixMilli(),
		BeforeAt: beforeAt, BeforeID: beforeID, RowLimit: int64(limit)}))
}

// PruneRoutineRuns deletes finished runs that ended before cutoff; active runs stay.
func (s *Store) PruneRoutineRuns(ctx context.Context, cutoff time.Time) error {
	return playersdb.New(s.tenant.write).PruneRoutineRuns(ctx, cutoff.UnixMilli())
}

// LastRoutineChapter is the chapter player last reached on card: its saved position
// or its listening history, whichever is newer; empty when there is neither.
func (s *Store) LastRoutineChapter(ctx context.Context, player, card string) (string, error) {
	rows, err := playersdb.New(s.tenant.read).LastRoutineChapter(ctx, playersdb.LastRoutineChapterParams{Player: player, Card: card})
	if err != nil || len(rows) == 0 {
		return "", err
	}
	return rows[0], nil
}
