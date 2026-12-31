-- name: GetCheckinSettings :one
SELECT id, enabled, install_id, last_sent_at, last_status, last_payload_json
FROM checkin_settings
WHERE id = 1;

-- name: SaveCheckinSettings :exec
UPDATE checkin_settings
SET enabled = sqlc.arg(enabled),
    install_id = sqlc.arg(install_id),
    last_sent_at = sqlc.arg(last_sent_at),
    last_status = sqlc.arg(last_status),
    last_payload_json = sqlc.arg(last_payload_json)
WHERE id = 1;
