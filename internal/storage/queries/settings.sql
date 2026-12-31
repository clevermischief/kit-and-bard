-- name: GetSetting :one
SELECT value FROM settings WHERE tenant_id = ? AND key = ?;

-- name: PutSetting :exec
INSERT INTO settings (tenant_id, key, value) VALUES (?, ?, ?)
ON CONFLICT (tenant_id, key) DO UPDATE SET value = excluded.value;

-- name: DeleteSetting :exec
DELETE FROM settings WHERE tenant_id = ? AND key = ?;
