-- name: InitializePlayerCollection :exec
INSERT INTO player_collection (id,tenant_id,revision) VALUES (1, 'default', 0);

-- name: InitializeBatterySettings :exec
INSERT INTO battery_settings (id,tenant_id,revision,enabled,retention_days,card_context) VALUES (1, 'default', 1, 1, 365, 0);
