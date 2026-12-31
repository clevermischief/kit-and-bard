-- name: ReadYotoAccounts :many
SELECT CAST(json_array(id) AS TEXT) AS cursor, CAST(json_object('id', id, 'tenant_id', tenant_id, 'refresh_cipher', hex(refresh_cipher), 'client_id', client_id, 'redirect_uri', redirect_uri, 'access_expires_at', access_expires_at, 'refresh_in_progress', refresh_in_progress, 'status', status) AS TEXT) AS record FROM yoto_accounts WHERE id >= json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]') AND (CAST(sqlc.arg(first_page) AS INTEGER) = 1 OR id > json_extract(CAST(sqlc.arg(after_key) AS TEXT), '$[0]')) ORDER BY id LIMIT 256;

-- name: ClearYotoAccounts :exec
DELETE FROM yoto_accounts;

-- name: ImportYotoAccounts :exec
INSERT INTO yoto_accounts (id, tenant_id, refresh_cipher, client_id, redirect_uri, access_expires_at, refresh_in_progress, status) VALUES (json_extract(CAST(sqlc.arg(record) AS TEXT), '$.id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.tenant_id'), unhex(json_extract(CAST(sqlc.arg(record) AS TEXT), '$.refresh_cipher')), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.client_id'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.redirect_uri'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.access_expires_at'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.refresh_in_progress'), json_extract(CAST(sqlc.arg(record) AS TEXT), '$.status'));
