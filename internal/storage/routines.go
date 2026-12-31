package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"kitandbard/internal/routines"
	"kitandbard/internal/storage/playersdb"
)

// Routines belong to Players. Name, enabled and players are columns; days, times
// and steps are the definition JSON. The store does not validate: the routine service
// does, with references it can check.

type routineBody struct {
	Days  string          `json:"days"`
	Times []string        `json:"times"`
	Steps []routines.Step `json:"steps"`
}

func routineRow(row playersdb.Routine, players []string) (routines.Routine, error) {
	var body routineBody
	if err := json.Unmarshal([]byte(row.Definition), &body); err != nil {
		return routines.Routine{}, errors.New("invalid routine definition")
	}
	if players == nil {
		players = []string{}
	}
	return routines.Routine{ID: row.ID, Revision: row.Revision, UpdatedAt: time.UnixMilli(row.UpdatedAt),
		Definition: routines.Definition{Name: row.Name, Enabled: row.Enabled == 1, Days: body.Days, Times: body.Times, Players: players, Steps: body.Steps}}, nil
}

func routineDefinition(def routines.Definition) (string, error) {
	raw, err := json.Marshal(routineBody{Days: def.Days, Times: def.Times, Steps: def.Steps})
	return string(raw), err
}

func (s *Store) Routines(ctx context.Context) ([]routines.Routine, error) {
	tx, err := s.tenant.read.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	all, err := loadRoutines(ctx, playersdb.New(tx))
	if err != nil {
		return nil, err
	}
	return all, tx.Commit()
}

func loadRoutines(ctx context.Context, q *playersdb.Queries) ([]routines.Routine, error) {
	rows, err := q.Routines(ctx)
	if err != nil {
		return nil, err
	}
	links, err := q.RoutinePlayerLinks(ctx)
	if err != nil {
		return nil, err
	}
	players := map[int64][]string{}
	for _, link := range links {
		players[link.RoutineID] = append(players[link.RoutineID], link.PlayerID)
	}
	all := make([]routines.Routine, 0, len(rows))
	for _, row := range rows {
		r, err := routineRow(row, players[row.ID])
		if err != nil {
			return nil, err
		}
		all = append(all, r)
	}
	return all, nil
}

func (s *Store) Routine(ctx context.Context, id int64) (routines.Routine, error) {
	all, err := s.Routines(ctx)
	if err != nil {
		return routines.Routine{}, err
	}
	for _, r := range all {
		if r.ID == id {
			return r, nil
		}
	}
	return routines.Routine{}, routines.ErrNotFound
}

func (s *Store) CreateRoutine(ctx context.Context, def routines.Definition, now time.Time) (routines.Routine, error) {
	body, err := routineDefinition(def)
	if err != nil {
		return routines.Routine{}, err
	}
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return routines.Routine{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	id, err := q.CreateRoutine(ctx, playersdb.CreateRoutineParams{Name: def.Name, Enabled: boolInt(def.Enabled), Definition: body, UpdatedAt: now.UnixMilli()})
	if err != nil {
		return routines.Routine{}, err
	}
	if err := linkRoutinePlayers(ctx, q, id, def.Players); err != nil {
		return routines.Routine{}, err
	}
	if err := tx.Commit(); err != nil {
		return routines.Routine{}, err
	}
	return routines.Routine{ID: id, Revision: 1, UpdatedAt: time.UnixMilli(now.UnixMilli()), Definition: def}, nil
}

// UpdateRoutine saves r if its revision is still current and returns it with the next one.
func (s *Store) UpdateRoutine(ctx context.Context, r routines.Routine, now time.Time) (routines.Routine, error) {
	body, err := routineDefinition(r.Definition)
	if err != nil {
		return routines.Routine{}, err
	}
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return routines.Routine{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	count, err := q.UpdateRoutine(ctx, playersdb.UpdateRoutineParams{Name: r.Name, Enabled: boolInt(r.Enabled), Definition: body, UpdatedAt: now.UnixMilli(),
		ID: r.ID, Revision: r.Revision})
	if err != nil {
		return routines.Routine{}, err
	}
	if count != 1 {
		if _, err := q.Routine(ctx, r.ID); errors.Is(err, sql.ErrNoRows) {
			return routines.Routine{}, routines.ErrNotFound
		} else if err != nil {
			return routines.Routine{}, err
		}
		return routines.Routine{}, routines.ErrConflict
	}
	if err := linkRoutinePlayers(ctx, q, r.ID, r.Players); err != nil {
		return routines.Routine{}, err
	}
	if err := tx.Commit(); err != nil {
		return routines.Routine{}, err
	}
	r.Revision++
	r.UpdatedAt = time.UnixMilli(now.UnixMilli())
	return r, nil
}

func linkRoutinePlayers(ctx context.Context, q *playersdb.Queries, id int64, players []string) error {
	if err := q.UnlinkRoutinePlayers(ctx, id); err != nil {
		return err
	}
	for _, player := range players {
		if err := q.LinkRoutinePlayer(ctx, playersdb.LinkRoutinePlayerParams{RoutineID: id, PlayerID: player}); err != nil {
			return err
		}
	}
	return nil
}

// DeleteRoutine refuses a routine that another routine runs, checked in the same
// transaction so a save cannot slip in between.
func (s *Store) DeleteRoutine(ctx context.Context, id int64) error {
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	all, err := loadRoutines(ctx, q)
	if err != nil {
		return err
	}
	for _, r := range all {
		if r.ID != id && r.Calls(id) {
			return routines.ErrInUse
		}
	}
	count, err := q.DeleteRoutine(ctx, id)
	if err != nil {
		return err
	}
	if count == 0 {
		return routines.ErrNotFound
	}
	return tx.Commit()
}
