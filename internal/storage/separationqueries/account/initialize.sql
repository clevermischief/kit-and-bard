-- name: InitializeAccount :exec
INSERT INTO yoto_accounts (id,tenant_id,refresh_cipher,client_id,redirect_uri,access_expires_at,refresh_in_progress,status) VALUES (1, 'default', X'', '', '', 0, 0, 'not_linked');
