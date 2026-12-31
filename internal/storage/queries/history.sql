-- name: SaveHistoryEntry :exec
INSERT INTO listening_history
(id, tenant_id, player_id, card_id, chapter_key, track_key, chapter_title, track_title, started_at, ended_at, playback_source, source_started_at, insertion_observed_at, paused_at, resumed_at, play_send_id, book_place)
SELECT sqlc.arg(id), 'default', sqlc.arg(player_id), sqlc.arg(card_id), sqlc.arg(chapter_key), sqlc.arg(track_key), sqlc.arg(chapter_title), sqlc.arg(track_title), sqlc.arg(started_at), sqlc.arg(ended_at), sqlc.arg(playback_source), sqlc.arg(source_started_at), sqlc.arg(insertion_observed_at), sqlc.arg(paused_at), sqlc.arg(resumed_at), sqlc.arg(play_send_id), sqlc.arg(book_place)
WHERE COALESCE((SELECT p.history_paused FROM players p WHERE p.device_id = sqlc.arg(player_id)), 0) = 0
AND COALESCE((SELECT p.history_revision FROM players p WHERE p.device_id = sqlc.arg(player_id)), 0) = sqlc.arg(recording_revision)
ON CONFLICT(id) DO UPDATE SET ended_at = MAX(ended_at, excluded.ended_at),
chapter_title = excluded.chapter_title, track_title = excluded.track_title, playback_source = excluded.playback_source,
source_started_at = excluded.source_started_at, insertion_observed_at = excluded.insertion_observed_at,
paused_at = excluded.paused_at, resumed_at = excluded.resumed_at, play_send_id = excluded.play_send_id,
book_place = CASE WHEN excluded.book_place = '' THEN book_place ELSE excluded.book_place END;

-- name: HistoryHeads :many
SELECT h.* FROM listening_history h
WHERE h.id IN (SELECT (SELECT x.id FROM listening_history x WHERE x.player_id = p.player_id
ORDER BY x.started_at DESC, x.id DESC LIMIT 1)
FROM (SELECT DISTINCT player_id FROM listening_history) p);

-- name: PruneHistory :exec
DELETE FROM listening_history WHERE ended_at < ?;

-- name: SaveHistoryPlaySend :exec
INSERT INTO history_play_sends (id, player_id, card_id, sent_at)
SELECT sqlc.arg(id), sqlc.arg(player_id), sqlc.arg(card_id), sqlc.arg(sent_at)
WHERE COALESCE((SELECT p.history_paused FROM players p WHERE p.device_id = sqlc.arg(player_id)), 0) = 0
AND COALESCE((SELECT p.history_revision FROM players p WHERE p.device_id = sqlc.arg(player_id)), 0) = sqlc.arg(recording_revision)
ON CONFLICT(id) DO NOTHING;

-- name: PruneHistoryPlaySends :exec
DELETE FROM history_play_sends WHERE sent_at < ?;
