package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"kitandbard/internal/apikey"
	"kitandbard/internal/storage/playersdb"
)

// API keys, the jukebox among them, belong to Players: api_keys with their
// api_key_players and api_key_cards. The store keeps each secret's hash and the secret
// sealed by the service, and does not validate the scope: the service does.

func (s *Store) Keys(ctx context.Context) ([]apikey.Key, error) {
	tx, err := s.tenant.read.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	rows, err := q.Keys(ctx)
	if err != nil {
		return nil, err
	}
	players, err := q.KeyPlayerLinks(ctx)
	if err != nil {
		return nil, err
	}
	cards, err := q.KeyCardLinks(ctx)
	if err != nil {
		return nil, err
	}
	byPlayer, byCard := map[int64][]string{}, map[int64][]string{}
	for _, link := range players {
		byPlayer[link.KeyID] = append(byPlayer[link.KeyID], link.PlayerID)
	}
	for _, link := range cards {
		byCard[link.KeyID] = append(byCard[link.KeyID], link.CardID)
	}
	out := make([]apikey.Key, 0, len(rows))
	for _, row := range rows {
		j, err := keyFromRow(row, byPlayer[row.ID], byCard[row.ID])
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, tx.Commit()
}

// KeyBySecret reads one key, with its lists, by the hash of its key's secret.
func (s *Store) KeyBySecret(ctx context.Context, hash string) (apikey.Key, error) {
	tx, err := s.tenant.read.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return apikey.Key{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	row, err := q.KeyBySecret(ctx, hash)
	if errors.Is(err, sql.ErrNoRows) {
		return apikey.Key{}, apikey.ErrNotFound
	}
	if err != nil {
		return apikey.Key{}, err
	}
	j, err := loadKey(ctx, q, row)
	if err != nil {
		return apikey.Key{}, err
	}
	return j, tx.Commit()
}

// KeyByID returns one key for its cover addresses (apikey.Service.ArtAccess).
func (s *Store) KeyByID(ctx context.Context, id int64) (apikey.Key, error) {
	tx, err := s.tenant.read.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return apikey.Key{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	row, err := q.KeyByID(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return apikey.Key{}, apikey.ErrNotFound
	}
	if err != nil {
		return apikey.Key{}, err
	}
	j, err := loadKey(ctx, q, row)
	if err != nil {
		return apikey.Key{}, err
	}
	return j, tx.Commit()
}

func loadKey(ctx context.Context, q *playersdb.Queries, row playersdb.ApiKey) (apikey.Key, error) {
	players, err := q.KeyPlayers(ctx, row.ID)
	if err != nil {
		return apikey.Key{}, err
	}
	cards, err := q.KeyCards(ctx, row.ID)
	if err != nil {
		return apikey.Key{}, err
	}
	return keyFromRow(row, players, cards)
}

func keyFromRow(row playersdb.ApiKey, players, cards []string) (apikey.Key, error) {
	j := apikey.Key{ID: row.ID, Name: row.Name, AllPlayers: row.AllPlayers == 1, Players: players, AllCards: row.AllCards == 1, Cards: cards,
		Paused: row.Paused == 1, CreatedAt: row.CreatedAt, LastUsedAt: row.LastUsedAt, Revision: row.Revision, SecretHash: row.SecretHash, SecretSealed: row.SecretSealed,
		People: row.People, Theme: row.Theme, Preset: row.Preset, ExpiresAt: row.ExpiresAt, LastUsedIP: row.LastUsedIp}
	if err := json.Unmarshal([]byte(row.PeopleIds), &j.PeopleIDs); err != nil {
		return apikey.Key{}, err
	}
	if j.PeopleIDs == nil {
		j.PeopleIDs = []int64{}
	}
	if j.Players == nil {
		j.Players = []string{}
	}
	if j.Cards == nil {
		j.Cards = []string{}
	}
	if err := json.Unmarshal([]byte(row.Permissions), &j.Permissions); err != nil {
		return apikey.Key{}, err
	}
	slices.Sort(j.Permissions)
	if err := json.Unmarshal([]byte(row.Schedule), &j.Schedule); err != nil {
		return apikey.Key{}, err
	}
	if err := json.Unmarshal([]byte(row.Origins), &j.Origins); err != nil {
		return apikey.Key{}, err
	}
	if j.Permissions == nil {
		j.Permissions = []string{}
	}
	if j.Schedule == nil {
		j.Schedule = []apikey.Opening{}
	}
	if j.Origins == nil {
		j.Origins = []string{}
	}
	return j, nil
}

// keyJSON holds the JSON columns of a key.
type keyJSON struct{ permissions, schedule, origins, people string }

func encodeKey(j apikey.Key) (keyJSON, error) {
	permissions, err := json.Marshal(j.Permissions)
	if err != nil {
		return keyJSON{}, err
	}
	schedule, err := json.Marshal(j.Schedule)
	if err != nil {
		return keyJSON{}, err
	}
	origins, err := json.Marshal(j.Origins)
	if err != nil {
		return keyJSON{}, err
	}
	people, err := json.Marshal(j.PeopleIDs)
	if err != nil {
		return keyJSON{}, err
	}
	if j.PeopleIDs == nil {
		people = []byte("[]")
	}
	return keyJSON{string(permissions), string(schedule), string(origins), string(people)}, nil
}

func sqlFlag(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func (s *Store) CreateKey(ctx context.Context, j apikey.Key, key apikey.StoredSecret) (apikey.Key, error) {
	encoded, err := encodeKey(j)
	if err != nil {
		return apikey.Key{}, err
	}
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return apikey.Key{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	count, err := q.CountKeys(ctx)
	if err != nil {
		return apikey.Key{}, err
	}
	if count >= apikey.MaxKeys {
		return apikey.Key{}, apikey.ErrTooMany
	}
	id, err := q.CreateKey(ctx, playersdb.CreateKeyParams{Name: j.Name, SecretHash: key.Hash, SecretSealed: key.Sealed, AllPlayers: sqlFlag(j.AllPlayers), AllCards: sqlFlag(j.AllCards),
		Permissions: encoded.permissions, Schedule: encoded.schedule, Paused: sqlFlag(j.Paused), Origins: encoded.origins,
		People: j.People, PeopleIds: encoded.people, Theme: j.Theme, Preset: j.Preset, ExpiresAt: j.ExpiresAt, CreatedAt: j.CreatedAt})
	if err != nil {
		return apikey.Key{}, err
	}
	if err := linkKey(ctx, q, id, j); err != nil {
		return apikey.Key{}, err
	}
	j.ID, j.Revision, j.LastUsedAt, j.SecretHash, j.SecretSealed = id, 1, 0, key.Hash, key.Sealed
	return j, tx.Commit()
}

func (s *Store) UpdateKey(ctx context.Context, j apikey.Key) (apikey.Key, error) {
	encoded, err := encodeKey(j)
	if err != nil {
		return apikey.Key{}, err
	}
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return apikey.Key{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	count, err := q.UpdateKey(ctx, playersdb.UpdateKeyParams{Name: j.Name, AllPlayers: sqlFlag(j.AllPlayers), AllCards: sqlFlag(j.AllCards),
		Permissions: encoded.permissions, Schedule: encoded.schedule, Paused: sqlFlag(j.Paused), Origins: encoded.origins,
		People: j.People, PeopleIds: encoded.people, Theme: j.Theme, Preset: j.Preset, ExpiresAt: j.ExpiresAt, ID: j.ID, Revision: j.Revision})
	if err != nil {
		return apikey.Key{}, err
	}
	if count != 1 {
		return apikey.Key{}, missingOrChanged(ctx, q, j.ID)
	}
	if err := linkKey(ctx, q, j.ID, j); err != nil {
		return apikey.Key{}, err
	}
	saved, err := q.KeyByID(ctx, j.ID)
	if err != nil {
		return apikey.Key{}, err
	}
	out, err := loadKey(ctx, q, saved)
	if err != nil {
		return apikey.Key{}, err
	}
	return out, tx.Commit()
}

func missingOrChanged(ctx context.Context, q *playersdb.Queries, id int64) error {
	if _, err := q.KeyByID(ctx, id); errors.Is(err, sql.ErrNoRows) {
		return apikey.ErrNotFound
	} else if err != nil {
		return err
	}
	return apikey.ErrConflict
}

func linkKey(ctx context.Context, q *playersdb.Queries, id int64, j apikey.Key) error {
	if err := q.UnlinkKeyPlayers(ctx, id); err != nil {
		return err
	}
	for _, player := range j.Players {
		if err := q.LinkKeyPlayer(ctx, playersdb.LinkKeyPlayerParams{KeyID: id, PlayerID: player}); err != nil {
			return err
		}
	}
	if err := q.UnlinkKeyCards(ctx, id); err != nil {
		return err
	}
	for position, card := range j.Cards {
		if err := q.LinkKeyCard(ctx, playersdb.LinkKeyCardParams{KeyID: id, CardID: card, Position: int64(position)}); err != nil {
			return err
		}
	}
	return nil
}

// RotateKey replaces the secret; the old link stops matching at once.
func (s *Store) RotateKey(ctx context.Context, id int64, key apikey.StoredSecret) (apikey.Key, error) {
	tx, err := s.tenant.write.BeginTx(ctx, nil)
	if err != nil {
		return apikey.Key{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := playersdb.New(tx)
	count, err := q.RotateKey(ctx, playersdb.RotateKeyParams{SecretHash: key.Hash, SecretSealed: key.Sealed, ID: id})
	if err != nil {
		return apikey.Key{}, err
	}
	if count != 1 {
		return apikey.Key{}, apikey.ErrNotFound
	}
	row, err := q.KeyByID(ctx, id)
	if err != nil {
		return apikey.Key{}, err
	}
	out, err := loadKey(ctx, q, row)
	if err != nil {
		return apikey.Key{}, err
	}
	return out, tx.Commit()
}

// DeleteKey removes the key with its lists. Its command log entries stay, under its name.
func (s *Store) DeleteKey(ctx context.Context, id int64) error {
	count, err := playersdb.New(s.tenant.write).DeleteKey(ctx, id)
	if err != nil {
		return err
	}
	if count == 0 {
		return apikey.ErrNotFound
	}
	return nil
}

func (s *Store) TouchKey(ctx context.Context, id, at int64, ip string) error {
	return playersdb.New(s.tenant.write).TouchKey(ctx, playersdb.TouchKeyParams{At: at, Ip: ip, ID: id, Before: at - 60_000})
}
