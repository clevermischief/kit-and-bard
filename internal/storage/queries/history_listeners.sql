-- name: HistoryListenersBetween :many
SELECT h.entry_id, l.listener_id
FROM history_listeners h
JOIN listening_history e ON e.id = h.entry_id
LEFT JOIN history_listener_links l ON l.entry_id = h.entry_id
WHERE e.started_at >= sqlc.arg(from_at) AND e.started_at < sqlc.arg(to_at)
ORDER BY h.entry_id, l.listener_id;

-- name: HistoryEntryExists :one
SELECT count(*) FROM listening_history WHERE id = ?;

-- name: ClearHistoryListeners :exec
DELETE FROM history_listeners WHERE entry_id = ?;

-- name: SetHistoryListeners :exec
INSERT INTO history_listeners (entry_id, tenant_id, updated_at) VALUES (?, 'default', ?);

-- name: LinkHistoryListener :exec
INSERT INTO history_listener_links (entry_id, listener_id) VALUES (?, ?);

-- name: ClaimHistoryListeners :execrows
-- A jukebox child's answer: only for an entry nobody has answered, and only while the
-- listener profile exists. The WHERE clause keeps SQLite from reading ON CONFLICT as a join.
INSERT INTO history_listeners (entry_id, tenant_id, updated_at)
SELECT e.id, 'default', sqlc.arg(updated_at) FROM listening_history e
WHERE e.id = sqlc.arg(entry_id) AND EXISTS (SELECT 1 FROM listener_profiles p WHERE p.id = sqlc.arg(listener_id))
ON CONFLICT (entry_id) DO NOTHING;
