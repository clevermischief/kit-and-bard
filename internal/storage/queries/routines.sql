-- name: Routines :many
SELECT * FROM routines WHERE tenant_id = 'default' ORDER BY id;

-- name: Routine :one
SELECT * FROM routines WHERE tenant_id = 'default' AND id = ?;

-- name: RoutinePlayerLinks :many
SELECT routine_id, player_id FROM routine_players ORDER BY routine_id, player_id;

-- name: CreateRoutine :one
INSERT INTO routines (tenant_id, name, enabled, definition, revision, updated_at)
VALUES ('default', ?, ?, ?, 1, ?) RETURNING id;

-- name: UpdateRoutine :execrows
UPDATE routines SET name = ?, enabled = ?, definition = ?, revision = revision + 1, updated_at = ?
WHERE tenant_id = 'default' AND id = ? AND revision = ?;

-- name: DeleteRoutine :execrows
DELETE FROM routines WHERE tenant_id = 'default' AND id = ?;

-- name: UnlinkRoutinePlayers :exec
DELETE FROM routine_players WHERE routine_id = ?;

-- name: LinkRoutinePlayer :exec
INSERT INTO routine_players (routine_id, player_id) VALUES (?, ?);

-- name: ActiveRoutineRunID :one
SELECT id FROM routine_runs WHERE device_id = ? AND status IN ('waiting', 'running');

-- name: InsertRoutineRun :one
INSERT INTO routine_runs (tenant_id, routine_id, device_id, scheduled, slot, depth, status, step, state, next_wake_at, started_at, ended_at, detail, saved_at)
VALUES ('default', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT DO NOTHING RETURNING id;

-- name: SaveRoutineRun :execrows
UPDATE routine_runs SET status = ?, step = ?, state = ?, next_wake_at = ?, ended_at = ?, detail = ?, saved_at = ?
WHERE tenant_id = 'default' AND id = ?;

-- name: RoutineRun :one
SELECT * FROM routine_runs WHERE tenant_id = 'default' AND id = ?;

-- name: ActiveRoutineRuns :many
SELECT * FROM routine_runs WHERE tenant_id = 'default' AND status IN ('waiting', 'running') ORDER BY id;

-- name: RoutineRuns :many
SELECT * FROM routine_runs
WHERE tenant_id = 'default' AND (CAST(sqlc.arg(device_id) AS TEXT) = '' OR device_id = sqlc.arg(device_id))
  AND started_at >= sqlc.arg(since)
  AND (started_at, id) < (sqlc.arg(before_at), sqlc.arg(before_id))
ORDER BY started_at DESC, id DESC LIMIT sqlc.arg(row_limit);

-- name: PruneRoutineRuns :exec
DELETE FROM routine_runs WHERE ended_at IS NOT NULL AND ended_at < CAST(sqlc.arg(cutoff) AS INTEGER);

-- name: LastRoutineChapter :many
SELECT u.chapter_key FROM (
  SELECT b.chapter_key AS chapter_key, b.observed_at AS at FROM bookmark_points b
  WHERE b.player_id = CAST(sqlc.arg(player) AS TEXT) AND b.card_id = CAST(sqlc.arg(card) AS TEXT)
  UNION ALL
  SELECT h.chapter_key AS chapter_key, h.ended_at AS at FROM listening_history h
  WHERE h.player_id = CAST(sqlc.arg(player) AS TEXT) AND h.card_id = CAST(sqlc.arg(card) AS TEXT)
) u ORDER BY u.at DESC LIMIT 1;
