-- name: ShortcutPlayer :one
SELECT EXISTS(SELECT 1 FROM players WHERE device_id = ? AND hidden = 0 AND active = 1);

-- name: RecentShortcuts :many
SELECT h.card_id, CAST(MAX(h.ended_at) AS INTEGER) AS observed_at FROM listening_history h
WHERE h.player_id = sqlc.arg(player_id)
AND h.card_id IN (SELECT CAST(value AS TEXT) FROM json_each(CAST(sqlc.arg(card_ids) AS TEXT)))
GROUP BY h.card_id ORDER BY observed_at DESC, h.card_id LIMIT 24;

-- name: ShortcutAvailable :one
SELECT EXISTS(SELECT 1 FROM players p
WHERE p.device_id = sqlc.arg(player_id) AND p.hidden = 0 AND p.active = 1
AND (CAST(sqlc.arg(pinned) AS INTEGER) = 1 OR EXISTS(
SELECT 1 FROM listening_history h WHERE h.player_id = p.device_id AND h.card_id = sqlc.arg(card_id)) OR EXISTS(
SELECT 1 FROM listener_favourites f JOIN listener_players lp ON lp.listener_id = f.listener_id
WHERE lp.player_id = p.device_id AND f.card_id = sqlc.arg(card_id))));

-- Favourites of the listeners linked to this player.
-- name: PlayerListenerFavourites :many
SELECT DISTINCT f.card_id FROM listener_favourites f JOIN listener_players lp ON lp.listener_id = f.listener_id
WHERE lp.player_id = ? ORDER BY f.card_id;
