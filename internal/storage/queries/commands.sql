-- The command log.

-- name: AddCommand :exec
INSERT INTO command_log (at, player_id, player_name, action, detail, source_kind, source_id, source_name, via, client_ip, result)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: Commands :many
SELECT id, at, player_id, player_name, action, detail, source_kind, source_id, source_name, via, client_ip, result FROM command_log
WHERE (CAST(sqlc.arg(player) AS TEXT) = '' OR player_id = sqlc.arg(player))
 AND (CAST(sqlc.arg(kind) AS TEXT) = '' OR source_kind = sqlc.arg(kind))
 AND (CAST(sqlc.arg(source) AS INTEGER) = 0 OR source_id = sqlc.arg(source))
 AND (CAST(sqlc.arg(before) AS INTEGER) = 0 OR id < sqlc.arg(before))
ORDER BY id DESC LIMIT sqlc.arg(page_size);

-- name: PruneCommands :exec
DELETE FROM command_log WHERE at < sqlc.arg(before);
