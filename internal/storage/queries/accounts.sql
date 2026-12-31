-- Grant 1 is the Players app's household grant, grant 2 the Studio app's.

-- name: Account :one
SELECT * FROM yoto_accounts WHERE id = sqlc.arg(id);

-- name: GrantCiphers :many
SELECT refresh_cipher FROM yoto_accounts ORDER BY id;

-- name: SaveAccount :exec
UPDATE yoto_accounts SET refresh_cipher = ?, client_id = ?, redirect_uri = ?,
    access_expires_at = ?, refresh_in_progress = 0, status = 'ok' WHERE id = sqlc.arg(id);

-- name: BeginRefresh :execrows
UPDATE yoto_accounts SET refresh_in_progress = 1
WHERE id = sqlc.arg(id) AND status = 'ok' AND refresh_in_progress = 0;

-- name: CancelUnsentRefresh :execrows
UPDATE yoto_accounts SET refresh_in_progress = 0
WHERE id = sqlc.arg(id) AND status = 'ok' AND refresh_in_progress = 1;

-- name: RequireSignIn :exec
UPDATE yoto_accounts SET refresh_cipher = X'', refresh_in_progress = 0,
    access_expires_at = 0, status = 'needs_sign_in' WHERE id = sqlc.arg(id);

-- name: RequireEverySignIn :exec
UPDATE yoto_accounts SET refresh_cipher = X'', refresh_in_progress = 0,
    access_expires_at = 0, status = 'needs_sign_in';

-- name: DisconnectAccount :exec
UPDATE yoto_accounts SET refresh_cipher = X'', client_id = '', redirect_uri = '',
    access_expires_at = 0, refresh_in_progress = 0, status = 'not_linked'
WHERE id = sqlc.arg(id);
