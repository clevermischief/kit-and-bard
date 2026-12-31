package storage

import (
	"context"
	"encoding/json"

	"kitandbard/internal/commandlog"
	"kitandbard/internal/storage/playersdb"
)

// The command log belongs to Players.

func (s *Store) AddCommand(ctx context.Context, e commandlog.CommandEntry) error {
	detail, err := json.Marshal(e.Detail)
	if err != nil {
		return err
	}
	return playersdb.New(s.tenant.write).AddCommand(ctx, playersdb.AddCommandParams{At: e.At, PlayerID: e.PlayerID, PlayerName: e.PlayerName,
		Action: e.Action, Detail: string(detail), SourceKind: e.Source.Kind, SourceID: e.Source.ID, SourceName: e.Source.Name,
		Via: e.Source.Via, ClientIp: e.Source.ClientIP, Result: e.Result})
}

func (s *Store) Commands(ctx context.Context, f commandlog.Filter) ([]commandlog.CommandEntry, error) {
	rows, err := playersdb.New(s.tenant.read).Commands(ctx, playersdb.CommandsParams{Player: f.PlayerID, Kind: f.Kind, Source: f.SourceID,
		Before: f.Before, PageSize: int64(f.Limit)})
	if err != nil {
		return nil, err
	}
	out := make([]commandlog.CommandEntry, 0, len(rows))
	for _, row := range rows {
		e := commandlog.CommandEntry{ID: row.ID, At: row.At, PlayerID: row.PlayerID, PlayerName: row.PlayerName, Action: row.Action, Result: row.Result,
			Source: commandlog.CommandSource{Kind: row.SourceKind, ID: row.SourceID, Name: row.SourceName, Via: row.Via, ClientIP: row.ClientIp}}
		if err := json.Unmarshal([]byte(row.Detail), &e.Detail); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

func (s *Store) PruneCommands(ctx context.Context, before int64) error {
	return playersdb.New(s.tenant.write).PruneCommands(ctx, before)
}
