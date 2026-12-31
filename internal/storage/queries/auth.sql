-- name: UserCount :one
SELECT count(*) FROM users;

-- name: AdminCount :one
SELECT count(*) FROM users WHERE role = 'admin';

-- name: UserByName :one
SELECT * FROM users WHERE name = ?;

-- name: ClaimAdmin :one
INSERT INTO users (tenant_id, name, role, password_hash)
SELECT 'default', ?, 'admin', ? WHERE NOT EXISTS (SELECT 1 FROM users WHERE role = 'admin')
RETURNING *;

-- name: AddMember :one
INSERT INTO users (tenant_id, name, role, password_hash)
VALUES ('default', ?, 'member', ?) RETURNING *;

-- name: CreateSession :exec
INSERT INTO sessions (id_sha256, tenant_id, user_id, created_at, expires_at)
VALUES (?, 'default', ?, ?, ?);

-- name: FindSession :one
SELECT users.id, users.name, users.role, sessions.created_at FROM sessions
JOIN users ON users.id = sessions.user_id
WHERE sessions.id_sha256 = ? AND sessions.expires_at > ?;

-- name: TouchSession :execrows
UPDATE sessions SET expires_at = ? WHERE id_sha256 = ? AND expires_at > ?;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE id_sha256 = ?;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions WHERE expires_at <= ?;

-- name: ListSessions :many
SELECT id_sha256, created_at, expires_at FROM sessions
WHERE user_id = ? AND expires_at > ? ORDER BY created_at DESC;

-- name: RevokeOwnSession :exec
DELETE FROM sessions WHERE id_sha256 = ? AND user_id = ?;

-- name: LocalAdmin :one
SELECT * FROM users WHERE role = 'admin';

-- name: ReplaceAdminPassword :execrows
UPDATE users SET password_hash = sqlc.arg(new_hash)
WHERE role = 'admin' AND id = sqlc.arg(admin_id) AND password_hash = sqlc.arg(old_hash);

-- name: RevokeAdminSessions :exec
DELETE FROM sessions WHERE user_id = ?;

-- name: IssueAdminSession :execrows
INSERT INTO sessions (id_sha256, tenant_id, user_id, created_at, expires_at)
SELECT sqlc.arg(id_sha256), tenant_id, id, sqlc.arg(created_at), sqlc.arg(expires_at)
FROM users WHERE id = sqlc.arg(user_id) AND role = 'admin' AND password_hash = sqlc.arg(verified_hash);
