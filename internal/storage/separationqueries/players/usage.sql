-- name: LibraryCardUsage :many
SELECT card_id, played_at FROM card_usage
WHERE card_id IN (SELECT CAST(value AS TEXT) FROM json_each(sqlc.arg(card_ids)));

-- name: SetLibraryCardUsage :exec
INSERT INTO card_usage(card_id, tenant_id, played_at) VALUES (?, 'default', ?)
ON CONFLICT(card_id) DO UPDATE SET played_at = excluded.played_at;

-- name: ClearLibraryCardUsage :exec
DELETE FROM card_usage WHERE card_id = ?;

-- name: PruneLibraryCardUsage :exec
DELETE FROM card_usage WHERE card_id NOT IN
(SELECT CAST(value AS TEXT) FROM json_each(sqlc.arg(card_ids)));
