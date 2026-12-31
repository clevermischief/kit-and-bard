-- name: BatteryConfig :one
SELECT * FROM battery_settings WHERE id = 1 AND tenant_id = 'default';

-- name: PutBatteryConfig :execrows
UPDATE battery_settings SET revision = revision + 1, enabled = ?, retention_days = ?, card_context = ?
WHERE id = 1 AND tenant_id = 'default' AND revision = ?;

-- name: SaveBatterySample :exec
INSERT INTO battery_log(tenant_id,player_id,session_id,at,battery,charging,volume,battery_at,charging_at,volume_at,
 day_mode,streaming,sleep_timer,headphones,bluetooth,nightlight,day_bright,night_bright,dim_timeout,shutdown_timeout,conditions_at)
SELECT 'default',sqlc.arg(player_id),sqlc.arg(session_id),sqlc.arg(at),sqlc.narg(battery),sqlc.narg(charging),sqlc.narg(volume),sqlc.arg(battery_at),sqlc.arg(charging_at),sqlc.arg(volume_at),
 sqlc.narg(day_mode),sqlc.narg(streaming),sqlc.narg(sleep_timer),sqlc.narg(headphones),sqlc.narg(bluetooth),sqlc.narg(nightlight),
 sqlc.narg(day_bright),sqlc.narg(night_bright),sqlc.narg(dim_timeout),sqlc.narg(shutdown_timeout),sqlc.arg(conditions_at)
WHERE EXISTS(SELECT 1 FROM battery_settings WHERE id = 1 AND enabled = 1 AND revision = sqlc.arg(policy_revision))
AND sqlc.arg(at) >= sqlc.arg(cutoff)
ON CONFLICT(player_id,session_id,at) DO NOTHING;

-- name: SaveBatteryContext :exec
INSERT INTO battery_context(player_id,session_id,at,card_id,playback,card_at,playback_at)
SELECT sqlc.arg(player_id),sqlc.arg(session_id),sqlc.arg(at),sqlc.arg(card_id),sqlc.arg(playback),sqlc.arg(card_at),sqlc.arg(playback_at)
WHERE EXISTS(SELECT 1 FROM battery_settings WHERE id = 1 AND enabled = 1 AND card_context = 1 AND revision = sqlc.arg(policy_revision))
AND COALESCE((SELECT history_paused FROM players WHERE device_id = sqlc.arg(player_id)),0) = 0
AND COALESCE((SELECT p.history_revision FROM players p WHERE p.device_id = sqlc.arg(player_id)),0) = sqlc.arg(recording_revision)
AND sqlc.arg(card_at) >= sqlc.arg(context_cutoff) AND sqlc.arg(playback_at) >= sqlc.arg(context_cutoff)
AND EXISTS(SELECT 1 FROM battery_log WHERE player_id = sqlc.arg(player_id) AND session_id = sqlc.arg(session_id) AND at = sqlc.arg(at))
ON CONFLICT(player_id,session_id,at) DO NOTHING;

-- name: PruneBattery :exec
DELETE FROM battery_log WHERE at < ?;

-- name: PruneBatteryContext :exec
DELETE FROM battery_context WHERE card_at < sqlc.arg(cutoff) OR playback_at < sqlc.arg(cutoff)
OR NOT EXISTS(SELECT 1 FROM battery_settings WHERE id = 1 AND card_context = 1);
