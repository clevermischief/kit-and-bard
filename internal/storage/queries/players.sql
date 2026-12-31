-- name: PlayerRevision :one
SELECT revision FROM player_collection WHERE id = 1 AND tenant_id = 'default';

-- name: ListStoredPlayers :many
SELECT * FROM players WHERE tenant_id = 'default' ORDER BY sort_order, device_id;

-- name: DeactivatePlayers :exec
UPDATE players SET active = 0 WHERE tenant_id = 'default';

-- name: SavePlayerSnapshot :exec
INSERT INTO players (device_id, tenant_id, name, product_type, sort_order, active,
                     last_card_id, last_card_version_yoto, battery, charging, volume, observed_at, shell_colour)
VALUES (?, 'default', ?, ?, (SELECT COALESCE(MAX(sort_order) + 1, 0) FROM players), 1, ?, ?, ?, ?, ?, ?, 'white')
ON CONFLICT(device_id) DO UPDATE SET
    name = excluded.name, product_type = excluded.product_type, active = 1,
    last_card_id = excluded.last_card_id, last_card_version_yoto = excluded.last_card_version_yoto, battery = excluded.battery,
    charging = excluded.charging, volume = excluded.volume, observed_at = excluded.observed_at;

-- name: BumpPlayerRevision :exec
UPDATE player_collection SET revision = revision + 1 WHERE id = 1 AND tenant_id = 'default';

-- name: ClaimPlayerRevision :execrows
UPDATE player_collection SET revision = revision + 1
WHERE id = 1 AND tenant_id = 'default' AND revision = ?;

-- name: SetPlayerPreference :execrows
UPDATE players SET alias = sqlc.arg(alias), sort_order = sqlc.arg(sort_order), hidden = sqlc.arg(hidden), shell_colour = sqlc.arg(shell_colour),
history_revision = history_revision + CASE WHEN history_paused != sqlc.arg(history_paused) THEN 1 ELSE 0 END,
history_paused = sqlc.arg(history_paused)
WHERE device_id = sqlc.arg(device_id) AND tenant_id = 'default' AND active = 1;
