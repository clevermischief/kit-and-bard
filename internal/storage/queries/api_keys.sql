-- name: Keys :many
SELECT * FROM api_keys WHERE tenant_id = 'default' ORDER BY id;

-- name: KeyBySecret :one
SELECT * FROM api_keys WHERE tenant_id = 'default' AND secret_hash = ?;

-- name: KeyByID :one
SELECT * FROM api_keys WHERE tenant_id = 'default' AND id = ?;

-- name: KeyPlayerLinks :many
SELECT key_id, player_id FROM api_key_players ORDER BY key_id, player_id;

-- name: KeyCardLinks :many
SELECT key_id, card_id FROM api_key_cards ORDER BY key_id, position;

-- name: KeyPlayers :many
SELECT player_id FROM api_key_players WHERE key_id = ? ORDER BY player_id;

-- name: KeyCards :many
SELECT card_id FROM api_key_cards WHERE key_id = ? ORDER BY position;

-- name: CountKeys :one
SELECT count(*) FROM api_keys WHERE tenant_id = 'default';

-- name: CreateKey :one
INSERT INTO api_keys (tenant_id, name, secret_hash, secret_sealed, all_players, all_cards, permissions, schedule, paused, origins, people, people_ids, theme, preset, expires_at, created_at, last_used_at, revision)
VALUES ('default', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 1) RETURNING id;

-- name: UpdateKey :execrows
UPDATE api_keys SET name = ?, all_players = ?, all_cards = ?, permissions = ?, schedule = ?, paused = ?, origins = ?, people = ?, people_ids = ?, theme = ?, preset = ?, expires_at = ?, revision = revision + 1
WHERE tenant_id = 'default' AND id = ? AND revision = ?;

-- name: RotateKey :execrows
UPDATE api_keys SET secret_hash = ?, secret_sealed = ?, revision = revision + 1 WHERE tenant_id = 'default' AND id = ?;

-- name: TouchKey :exec
UPDATE api_keys SET last_used_at = sqlc.arg(at), last_used_ip = sqlc.arg(ip) WHERE tenant_id = 'default' AND id = sqlc.arg(id) AND (last_used_at < sqlc.arg(before) OR last_used_ip <> sqlc.arg(ip));

-- name: DeleteKey :execrows
DELETE FROM api_keys WHERE tenant_id = 'default' AND id = ?;

-- name: UnlinkKeyPlayers :exec
DELETE FROM api_key_players WHERE key_id = ?;

-- name: LinkKeyPlayer :exec
INSERT INTO api_key_players (key_id, player_id) VALUES (?, ?);

-- name: UnlinkKeyCards :exec
DELETE FROM api_key_cards WHERE key_id = ?;

-- name: LinkKeyCard :exec
INSERT INTO api_key_cards (key_id, card_id, position) VALUES (?, ?, ?);
