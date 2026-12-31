-- name: NotifyChannels :many
SELECT * FROM notify_channels WHERE tenant_id = 'default' ORDER BY id;

-- name: NotifyChannel :one
SELECT * FROM notify_channels WHERE tenant_id = 'default' AND id = ?;

-- name: CreateNotifyChannel :one
INSERT INTO notify_channels (tenant_id, kind, name, enabled, events, host, secret, revision, last_status, last_at)
VALUES ('default', ?, ?, ?, ?, ?, ?, 1, '', 0) RETURNING id;

-- name: UpdateNotifyChannel :execrows
UPDATE notify_channels SET name = ?, enabled = ?, events = ?, host = ?, secret = ?, revision = revision + 1
WHERE tenant_id = 'default' AND id = ? AND revision = ?;

-- name: DeleteNotifyChannel :execrows
DELETE FROM notify_channels WHERE tenant_id = 'default' AND id = ?;

-- name: RecordNotifyDelivery :exec
UPDATE notify_channels SET last_status = ?, last_at = ? WHERE tenant_id = 'default' AND id = ?;
