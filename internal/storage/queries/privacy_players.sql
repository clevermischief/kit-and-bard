-- name: CountPrivacyPlayers :one
SELECT COUNT(*) FROM players;

-- name: ListPrivacyPlayers :many
SELECT device_id, name, alias, product_type
FROM players
ORDER BY sort_order, device_id;

-- name: PrivacyHistorySummary :one
SELECT COUNT(*) AS count, CAST(COALESCE(MIN(started_at), 0) AS INTEGER) AS oldest
FROM listening_history;

-- name: PrivacyHistorySummaryForPlayer :one
SELECT COUNT(*) AS count, CAST(COALESCE(MIN(started_at), 0) AS INTEGER) AS oldest
FROM listening_history
WHERE player_id = sqlc.arg(player_id);

-- name: PrivacyBatterySummary :one
SELECT COUNT(*) AS count, CAST(COALESCE(MIN(at), 0) AS INTEGER) AS oldest
FROM battery_log;

-- name: PrivacyBatterySummaryForPlayer :one
SELECT COUNT(*) AS count, CAST(COALESCE(MIN(at), 0) AS INTEGER) AS oldest
FROM battery_log
WHERE player_id = sqlc.arg(player_id);

-- name: CountPrivacyBookmarks :one
SELECT COUNT(*) FROM bookmark_points;

-- name: CountPrivacyBookmarksForPlayer :one
SELECT COUNT(*) FROM bookmark_points WHERE player_id = sqlc.arg(player_id);

-- name: CountPrivacyListeners :one
SELECT COUNT(*) FROM listener_profiles;

-- name: CountPrivacyRoutines :one
SELECT COUNT(*) FROM routines;

-- name: CountPrivacyAPIKeys :one
SELECT COUNT(*) FROM api_keys;

-- name: CountPrivacyNotifyChannels :one
SELECT COUNT(*) FROM notify_channels;

-- name: CountPrivacyCommandLog :one
SELECT COUNT(*) FROM command_log;

-- name: CountPrivacyListenerLinksForPlayer :one
SELECT COUNT(*) FROM listener_players WHERE player_id = sqlc.arg(player_id);

-- name: CountPrivacyRoutineLinksForPlayer :one
SELECT COUNT(*) FROM routine_players WHERE player_id = sqlc.arg(player_id);

-- name: CountPrivacyAPIKeyLinksForPlayer :one
SELECT COUNT(*) FROM api_key_players WHERE player_id = sqlc.arg(player_id);

-- name: DeleteAllPrivacyHistoryListenerLinks :exec
DELETE FROM history_listener_links;

-- name: DeleteAllPrivacyHistoryListeners :exec
DELETE FROM history_listeners;

-- name: DeleteAllPrivacyHistoryPlaySends :exec
DELETE FROM history_play_sends;

-- name: DeleteAllPrivacyListeningHistory :execrows
DELETE FROM listening_history;

-- name: DeleteAllPrivacyListeningDays :exec
DELETE FROM listening_days;

-- name: DeleteAllPrivacyListeningFinishes :exec
DELETE FROM listening_finishes;

-- name: DeletePrivacyHistoryPlaySendsForPlayer :exec
DELETE FROM history_play_sends WHERE player_id = sqlc.arg(player_id);

-- name: DeletePrivacyListeningHistoryForPlayer :execrows
DELETE FROM listening_history WHERE player_id = sqlc.arg(player_id);

-- name: DeletePrivacyListeningDaysForPlayer :exec
DELETE FROM listening_days WHERE player_id = sqlc.arg(player_id);

-- name: DeletePrivacyListeningFinishesForPlayer :exec
DELETE FROM listening_finishes WHERE scope = sqlc.arg(player_id);

-- name: DeleteAllPrivacyBatteryLog :execrows
DELETE FROM battery_log;

-- name: DeletePrivacyBatteryLogForPlayer :execrows
DELETE FROM battery_log WHERE player_id = sqlc.arg(player_id);

-- name: DeletePrivacyBookmarksForPlayer :execrows
DELETE FROM bookmark_points WHERE player_id = sqlc.arg(player_id);

-- name: DeletePrivacyListenerPlayersForPlayer :execrows
DELETE FROM listener_players WHERE player_id = sqlc.arg(player_id);

-- name: DeletePrivacyRoutinePlayersForPlayer :execrows
DELETE FROM routine_players WHERE player_id = sqlc.arg(player_id);

-- name: DeletePrivacyRoutineRunsForPlayer :exec
DELETE FROM routine_runs WHERE device_id = sqlc.arg(player_id);

-- name: DeletePrivacyAPIKeyPlayersForPlayer :execrows
DELETE FROM api_key_players WHERE player_id = sqlc.arg(player_id);

-- name: DeletePrivacyCommandLogForPlayer :exec
DELETE FROM command_log WHERE player_id = sqlc.arg(player_id);

-- name: DeletePrivacyPlayer :execrows
DELETE FROM players WHERE device_id = sqlc.arg(player_id);

-- name: BumpPrivacyPlayerCollection :exec
UPDATE player_collection SET revision = revision + 1 WHERE id = 1;

-- name: FenceDeletedHistory :exec
UPDATE players SET history_revision = history_revision + 1
WHERE device_id = sqlc.arg(player_id) OR sqlc.arg(player_id) = '';
