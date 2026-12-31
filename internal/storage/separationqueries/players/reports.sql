-- Players-only reads: library metadata is composed after this snapshot.

-- name: ListHistory :many
SELECT h.*, COALESCE(NULLIF(p.alias, ''), p.name) AS player_name,
COALESCE(t.title, '') AS card_title
FROM listening_history h
JOIN players p ON p.device_id = h.player_id AND p.hidden = 0 AND p.active = 1
LEFT JOIN card_titles t ON t.card_id = h.card_id
WHERE h.ended_at >= sqlc.arg(from_time) AND h.started_at < sqlc.arg(to_time)
AND (sqlc.arg(player) = '' OR h.player_id = sqlc.arg(player))
AND (sqlc.arg(cursor_time) = 0 OR h.started_at < sqlc.arg(cursor_time)
OR (h.started_at = sqlc.arg(cursor_time) AND h.id < sqlc.arg(cursor_id)))
ORDER BY h.started_at DESC, h.id DESC LIMIT 101;

-- name: HistoryReport :many
SELECT h.*, COALESCE(NULLIF(p.alias, ''), p.name) AS player_name,
COALESCE(t.title, '') AS card_title
FROM listening_history h
JOIN players p ON p.device_id = h.player_id AND p.hidden = 0 AND p.active = 1
LEFT JOIN card_titles t ON t.card_id = h.card_id
WHERE h.ended_at >= sqlc.arg(from_time) AND h.started_at < sqlc.arg(to_time)
AND (sqlc.arg(player) = '' OR h.player_id = sqlc.arg(player))
ORDER BY h.started_at DESC, h.id DESC LIMIT 100001;

-- name: ReportBatteryConfig :one
SELECT * FROM battery_settings WHERE id = 1 AND tenant_id = 'default';

-- name: BatteryReportRows :many
SELECT b.*, COALESCE(c.card_id,'') AS card_id, COALESCE(c.playback,'') AS playback,
COALESCE(t.title,'') AS card_title,
CAST(COALESCE(c.card_at,0) AS INTEGER) AS card_at, CAST(COALESCE(c.playback_at,0) AS INTEGER) AS playback_at
FROM battery_log b JOIN players p ON p.device_id = b.player_id AND p.active = 1 AND p.hidden = 0 AND p.tenant_id = 'default'
LEFT JOIN battery_context c ON c.player_id = b.player_id AND c.session_id = b.session_id AND c.at = b.at
AND c.card_at >= sqlc.arg(context_cutoff) AND c.playback_at >= sqlc.arg(context_cutoff)
AND EXISTS(SELECT 1 FROM battery_settings WHERE id = 1 AND card_context = 1)
LEFT JOIN card_titles t ON t.card_id = c.card_id
WHERE b.player_id = sqlc.arg(player_id) AND b.at >= sqlc.arg(from_time) AND b.at < sqlc.arg(to_time)
ORDER BY b.at,b.session_id LIMIT 50001;

-- name: HistoryPlaySends :many
SELECT s.*, COALESCE(NULLIF(p.alias, ''), p.name) AS player_name,
COALESCE(t.title, '') AS card_title,
EXISTS(SELECT 1 FROM listening_history h WHERE h.play_send_id <> '' AND h.play_send_id = s.id) AS matched
FROM history_play_sends s
JOIN players p ON p.device_id=s.player_id AND p.hidden=0 AND p.active=1
LEFT JOIN card_titles t ON t.card_id=s.card_id
WHERE s.sent_at >= sqlc.arg(from_time) AND s.sent_at < sqlc.arg(to_time)
AND (sqlc.arg(player) = '' OR s.player_id=sqlc.arg(player))
ORDER BY s.sent_at DESC,s.id DESC LIMIT 100001;
