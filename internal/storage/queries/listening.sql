-- Daily totals and finished cards.

-- name: ListeningRows :many
SELECT id, player_id, card_id, chapter_key, chapter_title, started_at, ended_at, playback_source, source_started_at
FROM listening_history
WHERE ended_at >= sqlc.arg(from_time) AND started_at < sqlc.arg(to_time)
ORDER BY started_at, id LIMIT 100001;

-- name: ListeningCardRows :many
SELECT h.id, h.player_id, h.card_id, h.chapter_key, h.started_at, h.ended_at
FROM listening_history h JOIN players p ON p.device_id = h.player_id
WHERE h.card_id = sqlc.arg(card_id) AND h.started_at >= sqlc.arg(from_time)
AND (h.player_id = sqlc.arg(scope) OR (sqlc.arg(scope) = '' AND p.hidden = 0 AND p.active = 1))
ORDER BY h.started_at, h.id;

-- name: ListeningPlayed :many
SELECT DISTINCT card_id, player_id FROM listening_history
WHERE ended_at >= sqlc.arg(since) AND card_id <> '' ORDER BY card_id, player_id;

-- name: FirstListeningRow :one
SELECT CAST(COALESCE(MIN(started_at), 0) AS INTEGER) FROM listening_history;

-- name: DeleteListeningDays :exec
DELETE FROM listening_days WHERE day >= sqlc.arg(first_day) AND day <= sqlc.arg(last_day);

-- name: AddListeningDay :exec
INSERT INTO listening_days (day, player_id, card_id, milliseconds, chapters, sessions, hours) VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: PruneListeningDays :exec
DELETE FROM listening_days WHERE day < sqlc.arg(first_day);

-- name: ListeningDays :many
SELECT d.* FROM listening_days d JOIN players p ON p.device_id = d.player_id AND p.hidden = 0 AND p.active = 1
WHERE sqlc.arg(player) = '' OR d.player_id = sqlc.arg(player)
ORDER BY d.day, d.player_id, d.card_id;

-- name: LastListeningFinish :one
SELECT * FROM listening_finishes WHERE scope = sqlc.arg(scope) AND card_id = sqlc.arg(card_id) ORDER BY finished_at DESC LIMIT 1;

-- name: AddListeningFinish :exec
INSERT INTO listening_finishes (scope, card_id, finished_at, row_start, chapters, ticked) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (scope, card_id, finished_at) DO NOTHING;

-- name: ListeningFinishes :many
SELECT * FROM listening_finishes WHERE scope = sqlc.arg(scope) ORDER BY finished_at, card_id;

-- name: PruneListeningFinishes :exec
DELETE FROM listening_finishes WHERE finished_at < sqlc.arg(before);

-- name: ListeningPlayerNames :many
SELECT device_id, CAST(COALESCE(NULLIF(alias, ''), name) AS TEXT) AS name FROM players
WHERE hidden = 0 AND active = 1 ORDER BY sort_order, device_id;

-- name: ListeningKnownTitles :many
SELECT card_id, title FROM card_titles WHERE card_id IN (SELECT value FROM json_each(CAST(sqlc.arg(card_ids) AS TEXT)));
